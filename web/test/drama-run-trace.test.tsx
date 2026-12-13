import { expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { normalizeDramaSummary, type DramaSummaryResponse } from "../src/lib/drama/workflow";
import { ProjectOverview } from "../src/pages/projects/project-overview";

test("总览展示共享资产和真实参考图进度，点击打开资产，分集地图和总进度仍按四项统计", async () => {
    const dom = new Window({ url: "http://localhost/projects/p1" });
    const originals = new Map<string, PropertyDescriptor | undefined>();
    for (const [key, value] of Object.entries({ window: dom, document: dom.document, IS_REACT_ACT_ENVIRONMENT: true })) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        Object.defineProperty(globalThis, key, { configurable: true, value });
    }
    const host = document.createElement("div");
    const root = createRoot(host);
    const onOpenStage = mock(() => {});
    const noop = () => {};
    const props = { actionBusy: false, onContinue: noop, onOpenStage, onOpenEpisode: noop, onAuditAssets: noop, onSettings: noop, onAskAgent: noop, onOpenInbox: noop, onRepairPrompt: noop };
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
        castImagesReady: 2,
    } as DramaSummaryResponse;
    async function render() {
        const summary = normalizeDramaSummary(raw);
        await act(async () => root.render(<ProjectOverview {...props} summary={summary} />));
        expect(summary.workflow.steps).toHaveLength(4);
        expect(host.querySelector('[aria-label="制作总进度"]')?.getAttribute("aria-valuenow")).toBe("50");
        return host.querySelector<HTMLButtonElement>(".drama-run-trace-step.is-assets")!;
    }
    try {
        const assets = await render();
        expect([...host.querySelectorAll(".drama-run-trace-step strong")].map((label) => label.textContent)).toEqual(["剧本", "共享资产", "提示词", "视频", "成片"]);
        expect([...host.querySelectorAll('[role="columnheader"]')].map((label) => label.textContent)).toEqual(["分集", "剧本", "提示词", "视频", "成片"]);
        expect(assets.textContent).toContain("文字设定 5 项");
        expect(assets.textContent).toContain("参考图 2/5 就绪");
        expect(assets.textContent).toContain("手动生成");
        expect(host.textContent).toContain("可与参考图同时生成");
        raw.production.assetsReleased = true;
        expect((await render()).textContent).toContain("自动生成");
        raw.castImagesPending = 2;
        expect((await render()).textContent).toContain("2 张生成中");
        raw.inboxRetryCounts.images = 1;
        const failed = await render();
        expect(failed.textContent).toContain("1 张失败");
        expect(host.querySelectorAll(".drama-run-trace-step.is-blocked")).toHaveLength(1);
        await act(async () => failed.click());
        expect(onOpenStage).toHaveBeenCalledWith("assets");
        raw.inboxRetryCounts.images = raw.castImagesPending = 0;
        raw.castImagesReady = 5;
        expect((await render()).classList.contains("is-done")).toBe(true);
        delete raw.castImagesReady;
        expect((await render()).textContent).toContain("参考图 —/5");
    } finally {
        await act(async () => root.unmount());
        for (const [key, descriptor] of originals) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor);
            else Reflect.deleteProperty(globalThis, key);
        }
        await dom.happyDOM.abort();
    }
});
