import { useQuery } from "@tanstack/react-query";
import { useLocation } from "react-router";
import { workspaceAdminPage } from "@/lib/workspace-administration";
import { http } from "@/services/api/request";
import { useUserStore } from "@/stores/use-user-store";
import { AdminProvider } from "./admin-context";
import { AdminPageFrame, AdminShell } from "./components/admin-shell";
import "./theme/admin-tokens.css";
import "./theme/admin-chrome.css";

export default function AdminPage() {
    const actor = useUserStore((state) => state.user);
    const hydrated = useUserStore((state) => state.hydrated);
    const page = workspaceAdminPage(useLocation().pathname);

    if (!hydrated) return null;
    if (!actor && page && !page.adminOnly) {
        return <AdminShell><AdminPreview page={page} /></AdminShell>;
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

type LocalHealth = {
    ready: boolean;
    activeWorkerTasks: number;
    checks: { database: boolean; runtime: boolean; schema: boolean };
};

function AdminPreview({ page }: { page: NonNullable<ReturnType<typeof workspaceAdminPage>> }) {
    const health = useQuery({
        queryKey: ["local-workspace-health"],
        queryFn: ({ signal }) => http.get<LocalHealth>("/health", { signal, session: "public" }),
        enabled: !page.columns,
        staleTime: 10_000,
        retry: false,
    });
    const status = health.data;

    return (
        <AdminPageFrame title={page.title} description={page.description} scroll>
            <section className="rounded-xl border border-foreground/10 bg-background p-5">
                {page.columns ? (
                    <table className="w-full text-left text-sm">
                        <thead>
                            <tr>{page.columns.map((column) => <th key={column} scope="col" className="border-b border-foreground/10 px-3 py-3 font-medium">{column}</th>)}</tr>
                        </thead>
                        <tbody>
                            <tr><td colSpan={page.columns.length} className="px-3 py-10 text-center text-muted-foreground">界面预览，管理数据需管理员权限。</td></tr>
                        </tbody>
                    </table>
                ) : status ? (
                    <dl className="grid gap-5 sm:grid-cols-3">
                        {(page.path === "/admin"
                            ? [["工作台后端", status.ready ? "已就绪" : "准备中"], ["执行中的任务", status.activeWorkerTasks], ["本地数据库", status.checks.database ? "正常" : "不可用"]]
                            : [["数据库", status.checks.database ? "已就绪" : "不可用"], ["运行时", status.checks.runtime ? "已就绪" : "不可用"], ["数据库结构", status.checks.schema ? "已就绪" : "不可用"]]
                        ).map(([label, value]) => (
                            <div key={label}>
                                <dt className="text-sm text-muted-foreground">{label}</dt>
                                <dd className="mt-2 text-lg font-medium">{value}</dd>
                            </div>
                        ))}
                    </dl>
                ) : (
                    <p role="status" className="text-sm text-muted-foreground">{health.isError ? "当前无法读取本地服务状态。" : "正在读取本地服务状态…"}</p>
                )}
            </section>
        </AdminPageFrame>
    );
}
