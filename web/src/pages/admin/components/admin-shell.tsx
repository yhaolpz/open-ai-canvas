import { ConfigProvider, Dropdown } from "antd";
import type { MenuProps } from "antd";
import { Activity, ArrowLeft, ArrowRightLeft, History, ChevronDown, Home, MessageCircleMore, Moon, PanelLeftClose, PanelLeftOpen, RadioTower, Rows3, Shapes, Sun } from "lucide-react";
import { createContext, Suspense, useContext, useEffect, useState, type ReactNode } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { useTranslation } from "react-i18next";

import { BrandLogoFrame, StudioMark } from "@/components/brand/brand-logo";
import { publishWorkspaceSidebarCollapsed, readWorkspaceSidebarCollapsed, subscribeWorkspaceSidebarCollapsed } from "@/components/layout/workspace-sidebar-state";
import { AppFeedbackProvider } from "@/components/layout/app-feedback";
import { cn } from "@/lib/utils";
import { useThemeStore } from "@/stores/use-theme-store";
import { useGlobalAgentStore } from "@/stores/use-global-agent-store";
import { useUserStore } from "@/stores/use-user-store";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { workspaceAdminGroups } from "@/lib/workspace-administration";
import { usePersonalSettingsSections } from "@/pages/settings/settings-sections";
import { getIsolatedAdminAntTheme } from "../theme/admin-ant-theme";
import { AdminTooltip } from "../ui/controls";
import { AdminGlobalSearch } from "./admin-global-search";
import type { AdminSearchEntry } from "../lib/navigation-search";
import { AdminDensityProvider, useAdminDensity } from "./admin-density";
import "@/styles/admin-ui.css";
import "../theme/admin-tokens.css";
import "../theme/admin-chrome.css";

type AdminNavigationItem = {
    path: string;
    label: string;
    /** 折叠侧栏图标下方的两字名称，与用户端折叠导航保持一致。 */
    shortLabel: string;
    keywords?: string;
    icon: ReactNode;
    adminOnly?: boolean;
};

type AdminNavigationGroup = { key: string; label: string; items: AdminNavigationItem[] };

const AdminSearchEntriesContext = createContext<readonly AdminSearchEntry[]>([]);

const adminIcons: Record<string, ReactNode> = {
    "/admin/settings/system-performance": <Activity className="size-4" />,
    "/admin/channels": <RadioTower className="size-4" />,
    "/admin/workbench-tools": <Shapes className="size-4" />,
    "/admin/tasks": <History className="size-4" />,
  "/admin/migration": <ArrowRightLeft className="size-4" />,
};

const adminNavigation: AdminNavigationGroup[] = workspaceAdminGroups.map(({ key, label, pages }) => ({
    key,
    label,
    items: pages.map((page) => ({
        path: page.path,
        label: page.title,
        shortLabel: page.title.slice(0, 2),
        keywords: page.description,
        icon: adminIcons[page.path],
        adminOnly: page.adminOnly,
    })),
}));

function isAdminNavigationPath(pathname: string, navigationPath: string) {
    return pathname === navigationPath || pathname.startsWith(`${navigationPath}/`);
}

function findAdminNavigation(pathname: string, groups = adminNavigation) {
    for (const group of groups) {
        const item = group.items.find((candidate) => isAdminNavigationPath(pathname, candidate.path));
        if (item) return { group, item };
    }
    return undefined;
}

const previewNavigation = adminNavigation.map((group) => ({ ...group, items: group.items.filter((item) => !item.adminOnly) })).filter((group) => group.items.length > 0);

// 首次打开设置时展开个人与系统分组，之后沿用用户的折叠状态。
const expandedGroupsStorageKey = "admin-nav-expanded-groups-v3";

function readExpandedGroups(): Set<string> {
    const fallback = new Set(["personal", ...adminNavigation.map((group) => group.key)]);
    if (typeof window === "undefined") return fallback;
    try {
        const saved = JSON.parse(window.localStorage.getItem(expandedGroupsStorageKey) || "null") as string[] | null;
        return Array.isArray(saved) ? new Set(saved) : fallback;
    } catch {
        return fallback;
    }
}

function adminPopupContainer(node?: HTMLElement) {
    return document.getElementById("admin-root") || node?.closest("[data-admin-root]") || document.body;
}

export function AdminShell({ children }: { children?: ReactNode } = {}) {
    const userId = useUserStore((state) => state.user?.id);
    return (
        <AdminDensityProvider key={userId || "anonymous"} userId={userId}>
            <AdminShellLayout>{children}</AdminShellLayout>
        </AdminDensityProvider>
    );
}

function AdminShellLayout({ children }: { children?: ReactNode }) {
    const { t } = useTranslation();
    const { density } = useAdminDensity();
    const actor = useUserStore((state) => state.user);
    const { pathname, search } = useLocation();
    const { visibleSections, activeSection } = usePersonalSettingsSections(pathname === "/settings" ? new URLSearchParams(search).get("section") : null);
    const currentPath = pathname === "/settings" ? `/settings?section=${activeSection}` : pathname;
    const personalItems = visibleSections.map(({ key, icon: Icon }) => {
        const label = t(`settings.sections.${key}.label`);
        return { path: `/settings?section=${key}`, label, shortLabel: label.slice(0, 2), keywords: t(`settings.sections.${key}.description`), icon: <Icon className="size-4" /> };
    });
    const systemGroups = actor?.role === "admin" ? adminNavigation : actor ? [] : previewNavigation;
    const performancePath = "/admin/settings/system-performance";
    const diagnosis = personalItems.find(item => item.path === "/settings?section=diagnostics");
    const hasMonitoring = systemGroups.some(group => group.items.some(item => item.path === performancePath));
    const personalGroup: AdminNavigationGroup = {
        key: "personal",
        label: t("studio.personalSettings"),
        items: personalItems.filter(item => !hasMonitoring || item !== diagnosis),
    };
    const navigationGroups = [personalGroup, ...systemGroups.map(group => ({
        ...group,
        items: group.items.flatMap(item => item.path === performancePath && diagnosis ? [item, diagnosis] : [item]),
    }))];
    const searchEntries = navigationGroups.flatMap((group) => group.items.map((item) => ({ path: item.path, label: item.label, group: group.label, keywords: item.keywords })));
    const appearance = useAppearanceStore((state) => state.appearance);
    const [collapsed, setCollapsed] = useState(readWorkspaceSidebarCollapsed);
    const wordmark = !appearance.logoConfigured && !collapsed;
    const dark = useThemeStore((state) => state.theme === "dark");

    useEffect(() => {
        document.body.classList.add("admin-overlays");
        return () => document.body.classList.remove("admin-overlays");
    }, []);

    useEffect(() => {
        return subscribeWorkspaceSidebarCollapsed(setCollapsed);
    }, []);

    const toggleCollapsed = () => {
        const next = !collapsed;
        setCollapsed(next);
        publishWorkspaceSidebarCollapsed(next);
    };

    return (
        <ConfigProvider theme={getIsolatedAdminAntTheme(dark, appearance.activeSkin)} getPopupContainer={(node) => adminPopupContainer(node)}>
            <AppFeedbackProvider>
                <main id="admin-root" data-admin-root data-admin-density={density} className="admin-shell flex h-full min-h-0 overflow-hidden">
                    <aside className={cn("admin-sidebar hidden shrink-0 flex-col overflow-hidden lg:flex", collapsed && "is-collapsed")}>
                        <div className="admin-sidebar-identity shrink-0">
                            <div className={cn("admin-sidebar-brand-button", collapsed && "is-collapsed")}>
                                <BrandLogoFrame
                                    className={cn("admin-sidebar-brand-mark grid shrink-0 place-items-center", !appearance.logoConfigured && "is-builtin", wordmark && "is-wordmark")}
                                    logoClassName="size-5 object-contain"
                                    fallback={<StudioMark wordmark={wordmark} />}
                                />
                                {!collapsed ? <span className="admin-sidebar-brand-title">{appearance.brandName}<span className="ahab-beta">（Beta）</span></span> : null}
                            </div>
                        </div>
                        <AdminNavigation collapsed={collapsed} groups={navigationGroups} currentPath={currentPath} />
                        <div className={cn("admin-sidebar-footer shrink-0", collapsed && "is-collapsed")}>
                            <div className="admin-sidebar-footer-row">
                                <AdminTooltip title={collapsed ? t("studio.returnToStudio") : undefined} placement="right">
                                    <NavLink to="/" aria-label={collapsed ? t("studio.returnToStudio") : undefined} className={cn("admin-nav-link", collapsed && "is-collapsed")}>
                                        <Home className="size-4" strokeWidth={1.6} />
                                        {collapsed ? <span className="admin-nav-short-label">{t("studio.back")}</span> : <span>{t("studio.returnToStudio")}</span>}
                                    </NavLink>
                                </AdminTooltip>
                                {!collapsed ? (
                                    <button type="button" className="admin-sidebar-collapse-toggle" onClick={toggleCollapsed} aria-label="收起侧栏" title="收起侧栏" aria-expanded={!collapsed}>
                                        <PanelLeftClose className="size-4" strokeWidth={1.7} />
                                    </button>
                                ) : null}
                            </div>
                            {collapsed ? (
                                <button type="button" className="admin-sidebar-collapse-toggle is-collapsed" onClick={toggleCollapsed} aria-label="展开侧栏" title="展开侧栏">
                                    <PanelLeftOpen className="size-4" strokeWidth={1.7} />
                                </button>
                            ) : null}
                        </div>
                    </aside>
                    <section className="relative flex min-w-0 flex-1 flex-col overflow-hidden">
                        <MobileAdminNavigation groups={navigationGroups} currentPath={currentPath} />
                        <AdminSearchEntriesContext.Provider value={searchEntries}>
                            <Suspense
                                fallback={
                                    <div className="p-8 text-sm" role="status">
                                        正在加载管理页面…
                                    </div>
                                }
                            >
                                {children ?? <Outlet />}
                            </Suspense>
                        </AdminSearchEntriesContext.Provider>
                    </section>
                </main>
            </AppFeedbackProvider>
        </ConfigProvider>
    );
}

export function AdminPageFrame({
    title,
    description,
    actions,
    back,
    scroll = false,
    className,
    children,
}: {
    title: string;
    description?: ReactNode;
    actions?: ReactNode;
    back?: { label: string; onClick: () => void };
    scroll?: boolean;
    className?: string;
    children: ReactNode;
}) {
    const { t } = useTranslation();
    const location = useLocation();
    const current = findAdminNavigation(location.pathname);
    const searchEntries = useContext(AdminSearchEntriesContext);

    return (
        <div className={cn("admin-page-root", scroll && "admin-page-root-scrollable", className)}>
            <div className={cn("admin-page-frame", scroll && "admin-page-frame-scrollable")}>
                <header className="admin-page-header flex shrink-0 flex-col lg:flex-row lg:items-center lg:justify-between">
                    <div className="flex min-w-0 items-center gap-2">
                        {back ? (
                            <AdminTooltip title={back.label}>
                                <button type="button" className="admin-icon-button shrink-0" aria-label={back.label} onClick={back.onClick}>
                                    <ArrowLeft className="size-4" />
                                </button>
                            </AdminTooltip>
                        ) : null}
                        <div className="admin-page-title-block min-w-0">
                            <nav className="admin-page-location" aria-label="当前位置">
                                <span className="admin-page-location-section">{current?.group.label ?? t("nav.tools.settings")}</span>
                                <span className="admin-page-location-separator" aria-hidden="true">
                                    /
                                </span>
                                {back && current ? (
                                    <>
                                        <Link to={current.item.path} className="admin-page-location-section is-link">
                                            {current.item.label}
                                        </Link>
                                        <span className="admin-page-location-separator" aria-hidden="true">
                                            /
                                        </span>
                                    </>
                                ) : null}
                                <h1 className="admin-page-title truncate">{title}</h1>
                            </nav>
                            {description ? <p className="admin-page-description">{description}</p> : null}
                        </div>
                    </div>
                    <div className="admin-page-actions flex shrink-0 flex-wrap items-center">
                        {actions}
                        <AdminDensityButton />
                        <AdminThemeButton />
                        {searchEntries.length ? <AdminGlobalSearch entries={searchEntries} /> : null}
                    </div>
                </header>
                {children}
            </div>
        </div>
    );
}

function AdminDensityButton() {
    const { density, toggleDensity } = useAdminDensity();
    return (
        <AdminTooltip title={density === "compact" ? "切换为舒适行距" : "切换为紧凑行距"}>
            <button type="button" className="admin-density-toggle" onClick={toggleDensity} aria-label="紧凑表格行距" aria-pressed={density === "compact"}>
                <Rows3 className="size-4" aria-hidden="true" />
                <span className="admin-density-label">{density === "compact" ? "紧凑" : "舒适"}</span>
            </button>
        </AdminTooltip>
    );
}

function AdminThemeButton() {
    const theme = useThemeStore((state) => state.theme);
    const setTheme = useThemeStore((state) => state.setTheme);
    const dark = theme === "dark";

    return (
        <AdminTooltip title={dark ? "切换到浅色主题" : "切换到深色主题"} placement="bottom">
            <button type="button" className="admin-page-theme-toggle shrink-0" onClick={() => setTheme(dark ? "light" : "dark")} aria-label={dark ? "切换到浅色主题" : "切换到深色主题"}>
                {dark ? <Sun className="size-4" aria-hidden="true" /> : <Moon className="size-4" aria-hidden="true" />}
            </button>
        </AdminTooltip>
    );
}

function MobileAdminNavigation({ groups, currentPath }: { groups: AdminNavigationGroup[]; currentPath: string }) {
    const { t } = useTranslation();
    const current = findAdminNavigation(currentPath, groups);
    const currentItem = current?.item;
    const menuItems: MenuProps["items"] = groups.map((group) => ({
        type: "group",
        key: `group-${group.key}`,
        label: group.label,
        children: group.items.map((item) => ({
            key: item.path,
            label: (
                <Link to={item.path} className="admin-mobile-navigation-menu-link">
                    {item.icon}
                    <span>{item.label}</span>
                </Link>
            ),
        })),
    }));

    return (
        <nav className="admin-mobile-navigation flex shrink-0 items-center justify-between gap-2 lg:hidden" aria-label={t("settings.nav")}>
            <Dropdown menu={{ items: menuItems, selectable: true, selectedKeys: currentItem ? [currentItem.path] : [], className: "admin-mobile-navigation-menu" }} trigger={["click"]} placement="bottomLeft">
                <button type="button" className="admin-mobile-navigation-trigger" aria-label={t("settings.nav")}>
                    <span className="admin-mobile-navigation-current-icon">{currentItem?.icon}</span>
                    <span className="min-w-0 text-left">
                        <span className="admin-mobile-navigation-eyebrow">{t("nav.tools.settings")}</span>
                        <span className="admin-mobile-navigation-current-label">{currentItem?.label || t("nav.tools.settings")}</span>
                    </span>
                    <ChevronDown className="size-3.5 shrink-0" aria-hidden="true" />
                </button>
            </Dropdown>
            <div className="flex shrink-0 items-center gap-1">
                <button type="button" className="admin-mobile-navigation-action admin-mobile-agent-entry" aria-label="打开 Agent 助手" title="打开 Agent 助手" onClick={() => useGlobalAgentStore.getState().openAgent()}>
                    <MessageCircleMore className="size-4" />
                </button>
                <AdminTooltip title="返回创作台">
                    <Link to="/" className="admin-mobile-navigation-action" aria-label="返回创作台">
                        <Home className="size-4" aria-hidden="true" />
                    </Link>
                </AdminTooltip>
            </div>
        </nav>
    );
}

function AdminNavigation({ collapsed, groups, currentPath }: { collapsed: boolean; groups: AdminNavigationGroup[]; currentPath: string }) {
    const { t } = useTranslation();
    const currentGroupKey = findAdminNavigation(currentPath, groups)?.group.key;
    const [expandedGroups, setExpandedGroups] = useState(readExpandedGroups);

    // 进入某个分组的页面时自动展开该组，避免当前页藏在折叠分组里。
    useEffect(() => {
        if (!currentGroupKey) return;
        setExpandedGroups((current) => (current.has(currentGroupKey) ? current : new Set([...current, currentGroupKey])));
    }, [currentGroupKey]);

    useEffect(() => {
        window.localStorage.setItem(expandedGroupsStorageKey, JSON.stringify([...expandedGroups]));
    }, [expandedGroups]);

    const toggleGroup = (key: string) =>
        setExpandedGroups((current) => {
            const next = new Set(current);
            if (next.has(key)) next.delete(key);
            else next.add(key);
            return next;
        });

    const renderItem = (item: AdminNavigationItem) => {
        const active = isAdminNavigationPath(currentPath, item.path);
        return (
            <AdminTooltip key={item.path} delay={100} title={collapsed ? item.label : undefined} placement="right">
                <Link to={item.path} aria-label={collapsed ? item.label : undefined} aria-current={active ? "page" : undefined} className={cn("admin-nav-link", collapsed && "is-collapsed", active && "is-active")}>
                    {item.icon}
                    {collapsed ? <span className="admin-nav-short-label">{item.shortLabel}</span> : <span className="truncate">{item.label}</span>}
                </Link>
            </AdminTooltip>
        );
    };

    return (
        <nav className={cn("admin-sidebar-nav thin-scrollbar flex-1 overflow-y-auto", !collapsed && "is-tree")} aria-label={t("settings.nav")}>
            {groups.map((group) => {
                if (collapsed) {
                    return (
                        <div key={group.key} className="admin-nav-group">
                            <div className="admin-nav-collapsed-separator" />
                            <div className="admin-nav-group-items is-collapsed">{group.items.map(renderItem)}</div>
                        </div>
                    );
                }
                const expanded = expandedGroups.has(group.key);
                const panelId = `admin-nav-group-${group.key}`;
                return (
                    <div key={group.key} className={cn("admin-nav-group", group.key === currentGroupKey && "is-current")}>
                        <button type="button" className="admin-nav-group-toggle" aria-expanded={expanded} aria-controls={panelId} onClick={() => toggleGroup(group.key)}>
                            <span>{group.label}</span>
                            <ChevronDown className={cn("admin-nav-group-chevron size-3.5", !expanded && "is-collapsed")} aria-hidden="true" />
                        </button>
                        {expanded ? (
                            <div id={panelId} className="admin-nav-group-items">
                                {group.items.map(renderItem)}
                            </div>
                        ) : null}
                    </div>
                );
            })}
        </nav>
    );
}
