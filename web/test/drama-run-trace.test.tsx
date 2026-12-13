import { expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { normalizeDramaSummary, type DramaSummaryResponse } from "../src/lib/drama/workflow";
import { ProjectOverview } from "../src/pages/projects/project-overview";

test("总览与分集地图只显示四步，参考图失败不影响制作进度和分集跳转", async () => {
    const dom = new Window({ url: "http://localhost/projects/p1" });
    const originals = new Map<string, PropertyDescriptor | undefined>();
    for (const [key, value] of Object.entries({ window: dom, document: dom.document, IS_REACT_ACT_ENVIRONMENT: true })) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        Object.defineProperty(globalThis, key, { configurable: true, value });
    }
    const host = document.createElement("div");
    const root = createRoot(host);
    const onOpenStage = mock(() => {});
    const onOpenEpisode = mock((_id: string, _tab?: string) => {});
    const onOpenInbox = mock(() => {});
    const noop = () => {};
    const props = { actionBusy: false, onContinue: noop, onOpenStage, onOpenEpisode, onAuditAssets: noop, onSettings: noop, onAskAgent: noop, onOpenInbox, onRepairPrompt: noop };
    const raw = {
        project: { id: "p1", name: "短剧" },
        production: { status: "running", settings: { mediaMode: "manual", reviewMode: "auto" }, assetsReleased: false },
        episodes: [{ id: "ep1", number: 1, stage: "prompts", shotCount: 2, stats: { segments: 2, videoReady: 0, promptReady: 2 } }],
        inbox: [],
        inboxCount: 0,
        inboxFailureCount: 0,
        inboxRetryCounts: { images: 0, videos: 0 },
        jobCounts: {},
        castCount: 5,
    } as DramaSummaryResponse;
    async function render() {
        const summary = normalizeDramaSummary(raw);
        await act(async () => root.render(<ProjectOverview {...props} summary={summary} />));
        expect(summary.workflow.steps).toHaveLength(4);
        expect(host.querySelector('[aria-label="制作总进度"]')?.getAttribute("aria-valuenow")).toBe("50");
        const steps = [...host.querySelectorAll<HTMLButtonElement>(".drama-run-trace-step")];
        expect(steps.map((step) => step.querySelector("strong")?.textContent)).toEqual(["剧本", "提示词", "视频", "成片"]);
        expect([...host.querySelectorAll('[role="columnheader"]')].map((label) => label.textContent)).toEqual(["分集", "剧本", "提示词", "视频", "成片"]);
        expect(host.textContent).not.toContain("共享资产");
        expect(host.textContent).not.toContain("可与参考图同时生成");
        expect(host.querySelector(".drama-run-trace-step.is-blocked, .drama-overview-cell.is-error")).toBeNull();
        return steps;
    }
    try {
        await render();
        raw.inbox = [{ id: "cast:one", kind: "cast_failed", castId: "one", severity: "error", title: "角色参考图失败", detail: "请重试参考图", segmentIndex: 0 }];
        raw.inboxCount = raw.inboxFailureCount = raw.inboxRetryCounts.images = 1;
        const steps = await render();
        for (const step of steps) await act(async () => step.click());
        expect(onOpenEpisode.mock.calls).toEqual([
            ["ep1", "script"],
            ["ep1", "board"],
            ["ep1", "board"],
            ["ep1", "final"],
        ]);
        expect(onOpenInbox).not.toHaveBeenCalled();
        await act(async () => host.querySelector<HTMLButtonElement>(".drama-overview-matrix .drama-text-action")!.click());
        expect(onOpenStage).toHaveBeenCalledWith("studio");
        await act(async () => host.querySelector<HTMLButtonElement>(".drama-attention-main")!.click());
        expect(onOpenInbox).toHaveBeenCalledWith(raw.inbox[0]);
    } finally {
        await act(async () => root.unmount());
        for (const [key, descriptor] of originals) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor);
            else Reflect.deleteProperty(globalThis, key);
        }
        await dom.happyDOM.abort();
    }
});
