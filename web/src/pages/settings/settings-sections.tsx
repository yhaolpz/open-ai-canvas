import { useQuery } from "@tanstack/react-query";
import { BookMarked, Boxes, Bug, Cloud, MessageSquareText, RadioTower, ShieldCheck, SlidersHorizontal, Workflow } from "lucide-react";
import { RUNNINGHUB_PLUGIN_ID } from "@/lib/plugins/builtin/workflows";
import { arkPortraitOverviewQueryKey, getArkPortraitOverview } from "@/services/api/ark-portraits";
import { getUserOSSSetting } from "@/services/api/resources";
import { usePluginStore } from "@/stores/use-plugin-store";
import { useUserStore } from "@/stores/use-user-store";

const sections = [
    { key: "preferences", icon: SlidersHorizontal },
    { key: "models", icon: Boxes },
    { key: "channels", icon: RadioTower },
    { key: "prompts", icon: MessageSquareText },
    { key: "agent-memory", icon: BookMarked },
    { key: "runninghub", icon: Workflow },
    { key: "storage", icon: Cloud },
    { key: "ark-assets", icon: ShieldCheck },
    { key: "diagnostics", icon: Bug },
] as const;

export type ConfigSectionKey = (typeof sections)[number]["key"];

export function usePersonalSettingsSections(requestedSection: string | null) {
    const userId = useUserStore((state) => state.user?.id);
    const customChannelsEnabled = useUserStore((state) => state.features.customChannelsEnabled);
    const runningHubPluginEnabled = usePluginStore((state) => state.runtimeStatuses[RUNNINGHUB_PLUGIN_ID] === "enabled");
    const userOSSQueryKey = ["user-oss-setting", userId] as const;
    const userOSSQuery = useQuery({
        queryKey: userOSSQueryKey,
        queryFn: async ({ signal }) => (await getUserOSSSetting(signal)).setting,
        enabled: Boolean(userId),
        staleTime: 0,
        gcTime: 0,
        refetchOnWindowFocus: true,
        refetchInterval: 30_000,
    });
    const storageSetting = userOSSQuery.data?.allowUserS3 === true ? userOSSQuery.data : undefined;
    const arkOverviewQuery = useQuery({ queryKey: arkPortraitOverviewQueryKey, queryFn: ({ signal }) => getArkPortraitOverview(signal), enabled: Boolean(userId), staleTime: 60_000 });
    const arkAssetsVisible = arkOverviewQuery.data ? arkOverviewQuery.data.enabled : requestedSection === "ark-assets";
    const visibleSections = sections
        .filter((section) => section.key !== "channels" || customChannelsEnabled)
        .filter((section) => section.key !== "runninghub" || runningHubPluginEnabled)
        .filter((section) => section.key !== "ark-assets" || arkAssetsVisible)
        .filter((section) => section.key !== "storage" || Boolean(storageSetting));
    const fallback = requestedSection === "channels" && !customChannelsEnabled ? "models" : "preferences";
    const activeSection = visibleSections.find((section) => section.key === requestedSection)?.key ?? fallback;

    return { visibleSections, activeSection, customChannelsEnabled, runningHubPluginEnabled, storageSetting, userOSSQueryKey, storageLoaded: userOSSQuery.isSuccess };
}
