import { http } from "./request";

export type StudioCatalog = {
    endpoint: string;
    entries: Record<string, string[]>;
    unavailable: string[];
};

export function getStudioModels(signal?: AbortSignal) {
    return http.get<StudioCatalog>("/admin/studio-models", { signal });
}
