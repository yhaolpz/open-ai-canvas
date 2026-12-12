// Only the local Ahab video workflows accept this extension. Keep each
// workflow's draft separate so switching never sends another model's options.
export type StudioVideoOptions = {
    flow: number;
    promptMode?: "natural" | "h3";
    engine?: "auto" | "pi" | "pika";
    face?: "off" | "fast" | "quality";
    style?: "dialogue" | "action";
    upscale?: "none" | "relay" | "seed";
    speed?: number;
    seed?: number;
    scale?: number;
    steps?: number;
    transition?: number;
    piSteps?: number;
    realism?: boolean;
    cinematic?: boolean;
    mystic?: boolean;
    motion?: boolean;
    drive?: boolean;
    tiling?: boolean;
};
export function studioFlow(model: string) {
    return Number(/^ahab-comfy::ahab-video-([1-4])$/.exec(model)?.[1] || 0);
}
function unpack(value?: string): Record<number, StudioVideoOptions> {
    if (!value) return {};
    try {
        const parsed = JSON.parse(value);
        if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) return parsed;
    } catch {
        /* Ignore an unusable draft from an imported project. */
    }
    return {};
}
export function videoDraft(value: string | undefined, flow: number): StudioVideoOptions {
    const draft = unpack(value)[flow];
    if (draft?.flow !== flow) return { flow };
    // Old drafts must not override the resolution or the current attachments.
    const { mp: _mp, frames: _frames, ...current } = draft as StudioVideoOptions & { mp?: number; frames?: string };
    return current;
}
export function saveVideoDraft(value: string | undefined, draft: StudioVideoOptions) {
    return JSON.stringify({ ...unpack(value), [draft.flow]: draft });
}
export function studioVideoRequest(model: string, value?: string, firstFrame?: boolean) {
    const flow = studioFlow(model);
    if (!flow) return {};
    const draft = videoDraft(value, flow);
    const guide = firstFrame;
    return { studioVideo: { ...draft, promptMode: draft.promptMode || "natural", ...(guide ? { frames: "guide" } : {}) } };
}
