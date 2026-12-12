type WorkspaceAdminPage = {
    path: string;
    title: string;
    description: string;
    columns?: readonly string[];
    adminOnly?: boolean;
};

export const workspaceAdminGroups: readonly { key: string; label: string; pages: readonly WorkspaceAdminPage[] }[] = [
    {
        key: "overview",
        label: "监控与排查",
        pages: [
            { path: "/admin/settings/system-performance", title: "系统性能", description: "查看数据库和运行时的就绪状态。" },
        ],
    },
    {
        key: "models",
        label: "模型与资源",
        pages: [
            { path: "/admin/channels", title: "系统渠道", description: "查看镜像工作流及配套模型。" },
            { path: "/admin/prompt-templates", title: "提示词模板", description: "管理创作提示词和模板版本。", columns: ["模板", "用途", "更新时间"] },
            { path: "/admin/workbench-tools", title: "工作台工具", description: "管理创作入口和工具预设。", columns: ["工具", "能力", "状态"] },
        ],
    },
  {
    key: "history",
    label: "创作历史",
    pages: [
            { path: "/admin/tasks", title: "创作历史", description: "查看生成记录与任务队列。" },
      { path: "/admin/migration", title: "数据迁移", description: "导出或恢复创作台数据和关联文件。" },
    ],
  },
];

export function workspaceAdminPage(pathname: string) {
    const path = pathname.replace(/\/+$/, "");
    return workspaceAdminGroups.flatMap((group) => group.pages).find((page) => page.path === path);
}
