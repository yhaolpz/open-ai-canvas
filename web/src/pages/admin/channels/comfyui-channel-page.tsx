import { useQuery } from "@tanstack/react-query";
import { Button } from "antd";
import { Layers3, RefreshCw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";

import { studioGroups, studioInventory } from "@/lib/studio-models";
import { getStudioModels } from "@/services/api/studio-models";
import { AdminPageFrame } from "../components/admin-shell";


function FileList({ files }: { files: string[] }) {
    return (
        <ul className="m-0 grid list-none gap-1.5 p-0 text-xs leading-5 text-muted-foreground">
            {files.map((file) => <li key={file} className="break-all">{file}</li>)}
        </ul>
    );
}

export default function ComfyUIChannelPage() {
    const { t } = useTranslation();
    const { data, isError, isFetching, refetch } = useQuery({
        queryKey: ["admin", "studio-models"],
        queryFn: ({ signal }) => getStudioModels(signal),
        staleTime: 30_000,
        retry: false,
    });
    const { groups, auxiliary, workflows } = studioInventory(data?.entries ?? {});
    const folders = new Map<string, string[]>();
    for (const path of workflows) {
        const separator = path.lastIndexOf("/");
        const folder = separator < 0 ? "ComfyUI" : path.slice(0, separator);
        if (!folders.has(folder)) folders.set(folder, []);
        folders.get(folder)!.push(path.slice(separator + 1));
    }
    const connected = !!data?.endpoint && Object.keys(data.entries).length > 0;

    return (
        <AdminPageFrame
            title={t("studio.channels.title")}
            scroll
            actions={<>
                <Button icon={<RefreshCw className="size-3.5" />} loading={isFetching} onClick={() => void refetch()}>{t("studio.channels.refresh")}</Button>
                <Link className="admin-nav-link" to="/settings?section=models">{t("settings.sections.models.label")}</Link>
            </>}
        >
            <div className="grid min-w-0 gap-4">
                <section className="rounded-xl border border-foreground/10 bg-background p-5">
                    <div className="flex flex-wrap items-center gap-3">
                        <h2 className="text-base font-semibold">{t("studio.comfyUIEndpoint")}</h2>
                        {connected && <code className="break-all text-xs text-muted-foreground">{data.endpoint}</code>}
                        {connected && <span className="ml-auto text-xs">{t("studio.channels.flowCount", { count: workflows.length })}</span>}
                    </div>
                    <p role="status" className="mt-2 text-sm text-muted-foreground">
                        {isError ? t("studio.channels.error") : !data ? t("studio.channels.loading") :
                            !data.endpoint ? t("studio.endpointNotConfigured") : connected ? t("studio.channels.hint") : t("studio.channels.error")}
                    </p>
                    {data?.unavailable.length ? (
                        <p className="mt-2 break-words text-xs text-amber-600">{t("studio.channels.unavailable", { names: data.unavailable.join(", ") })}</p>
                    ) : null}
                </section>
                {connected && <section className="min-w-0 rounded-xl border border-foreground/10 bg-background p-5">
                    <h2 className="mb-4 flex items-center gap-2 text-base font-semibold"><Layers3 className="size-4" />{t("studio.channels.workflows")}</h2>
                    <div className="grid gap-x-5 gap-y-6 lg:grid-cols-2">
                        {[...folders.entries()].map(([name, names]) => (
                            <div key={name} className="min-w-0">
                                <h3 className="mb-2 text-sm font-medium text-muted-foreground">{name} · {names.length}</h3>
                                <ul className="m-0 list-none divide-y divide-foreground/10 p-0 text-sm">
                                    {names.map((file) => <li key={file} className="break-words py-2">{file}</li>)}
                                </ul>
                            </div>
                        ))}
                    </div>
                </section>}
                {connected && studioGroups.map((key) => {
                    const models = groups.get(key)!;
                    if (!models.length) return null;
                    return (
                        <details key={key} className="min-w-0 rounded-xl border border-foreground/10 bg-background px-5 py-3">
                            <summary className="cursor-pointer text-sm font-medium">{t("studio.channels." + key)} · {models.length}</summary>
                            {models.map(({ name, files }) => <div key={name} className="mt-4">
                                <h4 className="mb-1.5 text-sm font-medium">{name}</h4>
                                <FileList files={files} />
                            </div>)}
                        </details>
                    );
                })}
                {connected && Object.entries(auxiliary).map(([title, files]) =>
                    files.length > 0 && (
                        <details key={title} className="min-w-0 rounded-xl border border-foreground/10 bg-background px-5 py-3">
                            <summary className="cursor-pointer text-sm font-medium">{title} · {files.length}</summary>
                            <div className="mt-3"><FileList files={files} /></div>
                        </details>
                    )
                )}
            </div>
        </AdminPageFrame>
    );
}
