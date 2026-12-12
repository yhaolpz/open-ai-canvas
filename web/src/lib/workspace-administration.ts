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
            { path: "/admin", title: "运行总览", description: "查看本地服务状态和正在执行的任务。" },
            { path: "/admin/logs", title: "请求明细", description: "按请求查看模型、结果和耗时。", columns: ["请求时间", "模型", "状态", "耗时"] },
            { path: "/admin/settings/system-performance", title: "系统性能", description: "查看数据库和运行时的就绪状态。" },
        ],
    },
    {
        key: "models",
        label: "模型与资源",
        pages: [
            { path: "/admin/channels", title: "系统渠道", description: "管理推理渠道和各渠道提供的模型。", columns: ["名称", "模型", "状态"] },
            { path: "/admin/prompt-templates", title: "提示词模板", description: "管理创作提示词和模板版本。", columns: ["模板", "用途", "更新时间"] },
            { path: "/admin/workbench-tools", title: "工作台工具", description: "管理创作入口和工具预设。", columns: ["工具", "能力", "状态"] },
            { path: "/admin/plugins", title: "插件管理", description: "安装、启用和配置插件。", adminOnly: true },
            { path: "/admin/resources", title: "存储资源", description: "查看素材文件和存储占用。", columns: ["文件名", "类型", "大小"] },
        ],
    },
];

export function workspaceAdminPage(pathname: string) {
    const path = pathname.replace(/\/+$/, "");
    return workspaceAdminGroups.flatMap((group) => group.pages).find((page) => page.path === path);
}
