// label 是中文源文案（用于搜索与兜底），界面显示用 labelKey 经 i18n 翻译。
import { Archive, BookOpen, CircleDollarSign, Clapperboard, History, LayoutTemplate, PenLine, SlidersHorizontal } from "lucide-react";

export const navigationTools = [
    {
        slug: "create",
        label: "创作",
        labelKey: "nav.tools.create",
        icon: PenLine,
        section: "创作空间",
    },
    {
        slug: "projects",
        label: "短剧创作",
        labelKey: "nav.tools.projects",
        icon: Clapperboard,
        section: "创作空间",
    },
    {
        slug: "canvas",
        label: "画布",
        labelKey: "nav.tools.canvas",
        icon: LayoutTemplate,
        section: "创作空间",
    },
    {
        slug: "tasks",
        label: "任务",
        labelKey: "nav.tools.tasks",
        icon: History,
        section: "创作空间",
    },
    {
        slug: "assets",
        label: "素材",
        labelKey: "nav.tools.assets",
        icon: Archive,
        section: "创作空间",
    },
    {
        slug: "skills",
        label: "技能库",
        labelKey: "nav.tools.skills",
        icon: BookOpen,
        section: "工作台管理",
    },
    {
        slug: "wallet",
        label: "积分中心",
        labelKey: "nav.tools.wallet",
        icon: CircleDollarSign,
        section: "工作台管理",
    },
    {
        slug: "settings",
        label: "设置",
        labelKey: "nav.tools.settings",
        icon: SlidersHorizontal,
        section: "工作台管理",
    },
] as const;

export type NavigationToolSlug = (typeof navigationTools)[number]["slug"];
