import { useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Skeleton, Switch } from "antd";
import { useState } from "react";
import { Link } from "react-router";
import "@/lib/plugins/builtin";
import { OFFICIAL_APPLICATION_PLUGIN_IDS } from "@/lib/plugins/official-applications";
import { listRegisteredPlugins } from "@/lib/plugins/plugin-registry";
import { fetchAdminPlugins, setPluginPlatformAvailability, setUserPluginEnabled } from "@/services/api/plugins";
import { usePluginStore } from "@/stores/use-plugin-store";
import { AdminPageFrame } from "../components/admin-shell";

const plugins = OFFICIAL_APPLICATION_PLUGIN_IDS.map((id) => listRegisteredPlugins().find((plugin) => plugin.manifest.id === id));
const queryKey = ["studio", "plugins"] as const;

export default function AdminPluginsPage() {
    const { message } = App.useApp();
    const client = useQueryClient();
    const [saving, setSaving] = useState("");
    const { data, isPending, isError, refetch } = useQuery({ queryKey, queryFn: fetchAdminPlugins });
    const toggle = async (id: string, enabled: boolean) => {
        setSaving(id);
        try {
            const personal = id !== "official-asset-library";
            if (personal && enabled && !data?.states[id]?.platformAvailable) await setPluginPlatformAvailability(id, true);
            const state = personal ? await setUserPluginEnabled(id, enabled) : await setPluginPlatformAvailability(id, enabled);
            const store = usePluginStore.getState();
            store.setEnabled(id, state.effectiveEnabled);
            store.setPluginStates({ ...store.pluginStates, [id]: state });
            store.setRuntimeStatuses({ ...store.runtimeStatuses, [id]: state.effectiveEnabled ? "enabled" : "disabled" });
            await client.invalidateQueries({ queryKey });
        } catch (error) {
            message.error(error instanceof Error ? error.message : "插件设置保存失败");
        } finally {
            setSaving("");
        }
    };
    return (
        <AdminPageFrame title="插件管理" scroll>
            {isPending ? <Skeleton active /> : isError ? <Button onClick={() => void refetch()}>重新加载插件</Button> : (
                <div className="max-w-4xl divide-y divide-foreground/10 rounded-xl border border-foreground/10 bg-background px-5">
                    {plugins.map((plugin) => {
                        if (!plugin) return null;
                        const { id, name, description } = plugin.manifest;
                        const state = data?.states[id];
                        return (
                            <section key={id} className="flex items-center gap-4 py-5">
                                <div className="min-w-0 flex-1">
                                    <h2 className="text-sm font-semibold">{name}</h2>
                                    <p className="mt-1 max-w-2xl text-sm leading-6 text-muted-foreground">{description}</p>
                                </div>
                                {state?.effectiveEnabled && id === "runninghub-workflow-provider" && <Link to="/settings?section=runninghub">配置</Link>}
                                {state?.effectiveEnabled && id === "eagle-asset-connector" && <Link to="/admin/plugins/settings">配置</Link>}
                                <Switch aria-label={name} disabled={!state || !!saving} loading={saving === id} checked={state?.effectiveEnabled === true} onChange={(value) => void toggle(id, value)} />
                            </section>
                        );
                    })}
                </div>
            )}
        </AdminPageFrame>
    );
}
