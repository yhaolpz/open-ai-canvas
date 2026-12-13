import type { AgentEvent } from "@/services/api/agent";
import type { AgentCanvasPatch } from "@/lib/canvas/agent-canvas-patch";

type Options = {
    canvasId: string;
    applyPatches: (patches: AgentCanvasPatch[]) => Promise<unknown>;
    refresh: () => Promise<unknown>;
    onError: (error: unknown) => void;
    batchMs?: number;
    refreshIntervalMs?: number;
};

const canvasWriteTools = new Set([
    "canvas_create_storyboard",
    "canvas_edit_storyboard",
    "canvas_create_character",
    "canvas_edit_batch_table",
    "canvas_apply_ops",
    "canvas_arrange_nodes",
    "canvas_build_board",
    "generate_media",
    "generate_media_batch",
    "media_batch_control",
]);
const isCanvasChange = (event: AgentEvent) => event.type === "canvas_updated" || event.type === "canvas_undone";

/** Batch SSE bursts; only missing/out-of-order deltas need a rate-limited snapshot. */
export function createAgentCanvasSync(options: Options) {
    let patches: AgentCanvasPatch[] = [];
    let needsRefresh = false;
    let disposed = false;
    let running = false;
    let lastRefresh = -Infinity;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const schedule = () => {
        if (disposed || running || timer || (!patches.length && !needsRefresh)) return;
        const wait = patches.length ? (options.batchMs ?? 40) : Math.max(options.batchMs ?? 40, (options.refreshIntervalMs ?? 1000) - (Date.now() - lastRefresh));
        timer = setTimeout(() => {
            timer = undefined;
            void flush();
        }, wait);
    };
    const flush = async () => {
        if (disposed || running) return;
        running = true;
        const batch = patches;
        patches = [];
        try {
            if (batch.length) {
                try {
                    await options.applyPatches(batch);
                } catch {
                    needsRefresh = true;
                }
            }
            if (!disposed && needsRefresh && Date.now() - lastRefresh >= (options.refreshIntervalMs ?? 1000)) {
                needsRefresh = false;
                lastRefresh = Date.now();
                await options.refresh();
            }
        } catch (error) {
            if (!disposed) options.onError(error);
        } finally {
            running = false;
            schedule();
        }
    };
    let lastChange: { runId: string; seq: number; callId?: string } | undefined;
    const sync = {
        // A conversation GET can advance the chat cursor past buffered SSE events.
        // Project just the missed canvas changes without replaying tool actions or text.
        replay(runId: string, events: AgentEvent[]) {
            const after = lastChange?.runId === runId ? lastChange.seq : 0;
            for (const event of events) {
                if (event.runId === runId && event.seq > after && isCanvasChange(event)) sync.receive(event);
            }
        },
        receive(event: AgentEvent) {
            if (disposed || (event.payload.canvasId && event.payload.canvasId !== options.canvasId)) return;
            if (isCanvasChange(event)) lastChange = { runId: event.runId, seq: event.seq, callId: typeof event.payload.callId === "string" ? event.payload.callId : undefined };
            const patch = event.payload.canvasPatch as AgentCanvasPatch | undefined;
            const confirmed = lastChange?.runId === event.runId && lastChange.callId && lastChange.callId === event.payload.callId;
            if (patch && patch.canvasId === options.canvasId) {
                patches.push(patch);
            } else if (
                isCanvasChange(event) ||
                (!patches.length && (event.type === "generation_task_created" || event.type === "tool_failed" || event.type === "run_failed" || (event.type === "tool_completed" && !confirmed && canvasWriteTools.has(String(event.payload.toolName)))))
            ) {
                // A patch may be dropped even after earlier patches succeeded.
                // Keep the snapshot fallback available for every meaningful task
                // boundary; refreshes remain rate-limited below.
                needsRefresh = true;
            }
            schedule();
        },
        reconcile() {
            if (!disposed) {
                needsRefresh = true;
                schedule();
            }
        },
        dispose() {
            disposed = true;
            if (timer) clearTimeout(timer);
            patches = [];
        },
    };
    return sync;
}
