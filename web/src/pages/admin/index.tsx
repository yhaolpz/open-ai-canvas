import { Navigate, useLocation } from "react-router";
import { workspaceAdminPage } from "@/lib/workspace-administration";
import { useUserStore } from "@/stores/use-user-store";
import { AdminProvider } from "./admin-context";
import { AdminPageFrame, AdminShell } from "./components/admin-shell";
import "./theme/admin-tokens.css";
import "./theme/admin-chrome.css";

export default function AdminPage() {
    const actor = useUserStore((state) => state.user);
    const hydrated = useUserStore((state) => state.hydrated);
    const { pathname } = useLocation();
    const page = workspaceAdminPage(pathname);

    if (!hydrated) return null;
    if (pathname === "/admin" || pathname === "/admin/") return <Navigate to="/settings" replace />;
    if (!actor && page && !page.adminOnly) {
        return <AdminShell><AdminPageFrame title={page.title} scroll><p role="status">未能连接创作台服务，请刷新页面重试。</p></AdminPageFrame></AdminShell>;
    }
    if (actor?.role !== "admin") {
        return (
            <main data-admin-root className="admin-unauthorized">
                <div className="admin-unauthorized-card">
                    <h1>无权限</h1>
                    <p>当前账号不是管理员，无法访问后台。</p>
                </div>
            </main>
        );
    }

    return (
        <AdminProvider>
            <AdminShell />
        </AdminProvider>
    );
}
