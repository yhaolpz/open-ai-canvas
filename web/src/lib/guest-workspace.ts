import { workspaceAdminPage } from "./workspace-administration";

export function isGuestWorkspacePath(pathname: string) {
    const path = pathname.replace(/\/+$/, "") || "/";
    const adminPage = workspaceAdminPage(path);
    return path === "/" || path === "/create" || path === "/projects" || path === "/projects/new" || path === "/skills" || path === "/settings" || path === "/admin" || /^\/canvas(?:\/[^/]+)?$/.test(path) || Boolean(adminPage && !adminPage.adminOnly);
}
