import { expect, test } from "bun:test";
import { createZip } from "../src/lib/zip";
import { exportCanvasTransfer, readCanvasTransferArchive, safeTransferPath } from "../src/services/canvas-transfer";
import { useCanvasTransferStore } from "../src/stores/canvas/use-canvas-transfer-store";
import { createCanvasTransferHistory } from "../src/lib/canvas/canvas-transfer-history";
import type { CanvasNodeData } from "../src/types/canvas";
import type { CanvasProject } from "../src/stores/canvas/use-canvas-store";

const internal = { format: "ahab-studio.canvas-transfer", schemaVersion: 1, mode: "internal", exportedAt: "", ticket: { instanceId: "site", exportId: "export", claim: "one-package-only", expiresAt: "2099-01-01" } };

test("实际导出入口在模式选择期间取消立即结束且不进入保存", async () => {
    const controller = new AbortController();
    const progress: string[] = [];
    const pending = exportCanvasTransfer([], "cancel", (label) => progress.push(label), controller.signal);
    expect(useCanvasTransferStore.getState().exportChoice).not.toBeNull();
    controller.abort();
    expect(await pending).toBe(false);
    expect(useCanvasTransferStore.getState().exportChoice).toBeNull();
    expect(progress).toEqual([]);
});

test("站内包只读取领取凭证，不要求媒体文件", async () => {
    const archive = await readCanvasTransferArchive(await createZip([{ name: "transfer.json", data: JSON.stringify(internal) }]));
    expect(archive.manifest.mode).toBe("internal");
    expect(archive.manifest.snapshot).toBeUndefined();
});

test("拒绝路径穿越、重复路径和缺少媒体的完整包", async () => {
    for (const path of ["../a", "/a", "a/../b", "a\\b", "a//b", "C:a"]) expect(safeTransferPath(path)).toBe(false);
    expect(safeTransferPath("files/image.png")).toBe(true);
    await expect(readCanvasTransferArchive(await createZip([{ name: "../transfer.json", data: "{}" }]))).rejects.toThrow("路径");
    const portable = { ...internal, mode: "portable", ticket: undefined, snapshot: { projects: [], assets: [], files: [{ id: "missing", path: "files/missing", bytes: 1, sha256: "a".repeat(64) }] } };
    await expect(readCanvasTransferArchive(await createZip([{ name: "transfer.json", data: JSON.stringify(portable) }]))).rejects.toThrow("媒体文件缺失");
});

test("仅接受当前创作台的画布清单", async () => {
    const other = JSON.stringify({ ...internal, format: "other.canvas-transfer" });
    await expect(readCanvasTransferArchive(await createZip([{ name: "transfer.json", data: other }]))).rejects.toThrow("不支持");
    await expect(readCanvasTransferArchive(await createZip([{ name: "projects.json", data: "{}" }]))).rejects.toThrow("缺少有效画布清单");
});

test("完整包保留绘图文档、对应预览和素材清单", async () => {
    const drawingDocument = { version: 2, engine: "tldraw", drawingId: "drawing", previewStorageKey: "resource:preview" };
    const project = { id: "sample", nodes: [{ id: "drawing-node", type: "drawing", metadata: { drawingDocument } }] };
    const path = "files/preview.png";
    const sha256 = "8f8cbb7dcf46e0bc7d53265749a6c17d116093a6ba95e442764060c76fd4a86c";
    const files = [{ id: "preview", path, bytes: 3, kind: "image", mimeType: "image/png", sha256 }];
    const manifest = { ...internal, mode: "portable", ticket: undefined, snapshot: { projects: [project], assets: [], files } };
    const archive = await readCanvasTransferArchive(await createZip([{ name: "transfer.json", data: JSON.stringify(manifest) }, { name: path, data: "png" }]));
    expect(archive.manifest.snapshot).toEqual(manifest.snapshot);
    expect(archive.entries.get(path)?.size).toBe(3);
});

test("撤销导入组只移除本次戏段和片段，重做恢复且保留后续独立内容", () => {
    let project = {
        previsScenes: [{ id: "original" }, { id: "imported" }, { id: "later" }],
        timeline: {
            clips: [
                { id: "old", startMs: 0, durationMs: 100 },
                { id: "new", startMs: 100, durationMs: 200 },
            ],
            tracks: [{ id: "old-track" }, { id: "new-track" }],
            durationMs: 300,
        },
    } as unknown as CanvasProject;
    const frame = { id: "frame", metadata: { transferGroup: { nodeIds: ["node"], sceneIds: ["imported"], clipIds: ["new"], trackIds: ["new-track"] } } } as unknown as CanvasNodeData;
    const node = { id: "node" } as CanvasNodeData;
    const apply = createCanvasTransferHistory(
        () => project,
        (patch) => {
            project = { ...project, ...patch };
        },
    );
    apply([frame, node], []);
    expect(project.previsScenes.map((scene) => scene.id)).toEqual(["original", "later"]);
    expect(project.timeline!.clips.map((clip) => clip.id)).toEqual(["old"]);
    expect(project.timeline!.durationMs).toBe(100);
    apply([], [frame, node]);
    expect(project.previsScenes.map((scene) => scene.id)).toEqual(["original", "later", "imported"]);
    expect(project.timeline!.clips.map((clip) => clip.id)).toEqual(["old", "new"]);
    expect(project.timeline!.durationMs).toBe(300);
});
