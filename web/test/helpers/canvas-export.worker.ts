import { expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";

const started: string[] = [];
let active = 0;
let maximum = 0;
let release: () => void = () => {};
const gate = new Promise<void>((resolve) => {
    release = resolve;
});
const read = async (key: string) => {
    started.push(key);
    active += 1;
    maximum = Math.max(maximum, active);
    try {
        if (key === "resource:slow") await gate;
        if (key === "resource:failed") throw new Error("资源读取失败（403）");
        await new Promise((resolve) => setTimeout(resolve, 1));
        return new Blob([key], { type: "image/png" });
    } finally {
        active -= 1;
    }
};
mock.module("../../src/services/image-storage", () => ({ getImageBlob: read }));
mock.module("../../src/services/file-storage", () => ({ getMediaBlob: read }));
const { MediaPackage } = await import("../../src/lib/media-package");
const { readZip, createZip } = await import("../../src/lib/zip");

test("慢素材期间继续有界读取，完成后 ZIP 保留全部素材", async () => {
    const archive = new MediaPackage();
    const keys = ["resource:slow", ...Array.from({ length: 9 }, (_, i) => `image:user:${i}`)];
    const pending = archive.collect(keys, "files");
    try {
        await Promise.resolve();
        expect(started.length).toBeGreaterThan(1);
        expect(maximum).toBeLessThanOrEqual(4);
    } finally {
        release();
    }
    const assets = await pending;
    expect(assets.map((asset) => asset.storageKey)).toEqual(keys);
    const zip = await readZip(await archive.finish("assets.json", { files: assets }));
    for (const asset of assets) expect(await zip.get(asset.path)!.text()).toBe(asset.storageKey);
});

test("素材读取失败向调用方抛出，不能下载残缺包", async () => {
    await expect(new MediaPackage().collect(["resource:failed"], "files")).rejects.toThrow("403");
});

const downloads: Blob[] = [];
mock.module("file-saver", () => ({
    saveAs: (blob: Blob) => {
        downloads.push(blob);
    },
}));
mock.module("../../src/stores/canvas/use-canvas-store", () => ({ useCanvasStore: {} }));
mock.module("../../src/stores/use-asset-store", () => ({ useAssetStore: {} }));
mock.module("../../src/services/user-data-sync", () => ({ saveRemoteUserDataNow: async () => {}, refreshCanvasAfterAgent: async () => {} }));
mock.module("../../src/services/canvas-transfer-drawings", () => ({ prepareCanvasTransferDrawings: async () => [] }));
mock.module("../../src/stores/canvas/use-canvas-transfer-store", () => ({ useCanvasTransferStore: { getState: () => ({ chooseExport: async () => "portable" }) } }));
mock.module("../../src/hooks/use-canvas-transfer-access", () => ({ useCanvasTransferAccess: () => ({ allowed: true }) }));
let failExport = false;
const transferApi = await import("../../src/services/api/canvas-transfer");
mock.module("../../src/services/api/canvas-transfer", () => ({
    ...transferApi,
    createCanvasTransferExport: async (ids: string[], mode: string) => {
        expect(ids).toEqual(["canvas-export"]);
        expect(mode).toBe("portable");
        return { id: "sample" };
    },
    downloadCanvasTransferExport: async () => {
        if (failExport) throw new Error("资源读取失败（403）");
        const path = "files/image.png";
        const files = [{ id: "img", path, bytes: 3, mimeType: "image/png", kind: "image", sha256: "8f8cbb7dcf46e0bc7d53265749a6c17d116093a6ba95e442764060c76fd4a86c" }];
        const manifest = { format: "ahab-studio.canvas-transfer", schemaVersion: 1, mode: "portable", snapshot: { projects: [project("resource:img")], assets: [], files } };
        return createZip([{ name: "transfer.json", data: JSON.stringify(manifest) }, { name: path, data: "png" }]);
    },
}));
const { exportCanvasTransfer } = await import("../../src/services/canvas-transfer");

function project(storageKey: string): import("../../src/stores/canvas/use-canvas-store").CanvasProject {
    return {
        id: "canvas-export",
        title: "测试画布",
        nodes: [{ id: "image", type: "image", position: { x: 0, y: 0 }, width: 200, height: 100, metadata: { storageKey } }],
        connections: [],
        viewport: { x: 0, y: 0, k: 1 },
        createdAt: "",
        updatedAt: "",
    } as import("../../src/stores/canvas/use-canvas-store").CanvasProject;
}

test("完整包交付前校验现用清单，并报告导出进度", async () => {
    const progress: string[] = [];
    await exportCanvasTransfer([project("resource:img")], "测试", (label) => progress.push(label));
    expect(progress).toEqual(["正在保存画布并检查导出依赖…", "正在打包完整资源，完成后下载…"]);
    const zip = await readZip(downloads.at(-1)!);
    const manifest = JSON.parse(await zip.get("transfer.json")!.text());
    expect(await zip.get(manifest.snapshot.files[0].path)!.text()).toBe("png");
});

test("导出读取失败不触发下载", async () => {
    const before = downloads.length;
    failExport = true;
    try {
        await expect(exportCanvasTransfer([project("resource:img")], "测试", () => {})).rejects.toThrow("403");
        expect(downloads.length).toBe(before);
    } finally {
        failExport = false;
    }
});

const messages: Array<{ type: string; content: string }> = [];
const message = Object.fromEntries(
    ["loading", "success", "error"].map((type) => [
        type,
        ({ content }: { content: string | { props: { children: unknown[] } } }) => {
            messages.push({ type, content: typeof content === "string" ? content : String(content.props.children[0]) });
        },
    ]),
);
mock.module("antd", () => ({ App: { useApp: () => ({ message }) } }));
const { useCanvasExport } = await import("../../src/components/canvas/use-canvas-export");

test("导出入口立即提示、拒绝重复点击，失败后恢复并可重试", async () => {
    const dom = new Window();
    Object.defineProperties(globalThis, {
        window: { configurable: true, value: dom },
        document: { configurable: true, value: dom.document },
        IS_REACT_ACT_ENVIRONMENT: { configurable: true, value: true },
    });
    let state!: ReturnType<typeof useCanvasExport>;
    const root = createRoot(dom.document.createElement("div") as unknown as HTMLElement);
    function Harness() {
        state = useCanvasExport();
        return null;
    }
    try {
        await act(async () => root.render(createElement(Harness)));
        let rejectLoad!: (error: Error) => void;
        const loading = new Promise<import("../../src/stores/canvas/use-canvas-store").CanvasProject[]>((_resolve, reject) => {
            rejectLoad = reject;
        });
        let pending!: Promise<void>;
        let calls = 0;
        const load = () => {
            calls++;
            return loading;
        };
        await act(async () => {
            pending = state.exportProjects(load, "画布");
            await state.exportProjects(load, "画布");
        });
        expect(calls).toBe(1);
        expect(state.exporting).toBe(true);
        expect(messages.at(-1)).toEqual({ type: "loading", content: "正在读取画布，准备导出…" });
        await act(async () => {
            rejectLoad(new Error("画布读取失败"));
            await pending;
        });
        expect(state.exporting).toBe(false);
        expect(messages.at(-1)).toEqual({ type: "error", content: "画布读取失败" });
        await act(async () => {
            await state.exportProjects(async () => [project("image:user:retry")], "画布");
        });
        expect(state.exporting).toBe(false);
        expect(messages.at(-1)?.type).toBe("success");
    } finally {
        await act(async () => root.unmount());
        await dom.happyDOM.close();
    }
});
