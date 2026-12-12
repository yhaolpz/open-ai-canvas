import { CanvasNodeType, type CanvasNodeData } from "../../types/canvas";

type TextTurn = { id: string; mode?: string; status?: string; content: string; role: string; createdAt: string };

// Each completed text reply is a working copy. A repeated handoff must never
// replace a user's changes to that node or move their existing layout.
export function appendCreationTexts(existing: CanvasNodeData[], turns: TextTurn[], title: string, sourceId: string) {
    const ids = new Set(existing.map((node) => node.id));
    let x = existing.reduce((right, node) => Math.max(right, node.position.x + node.width + 72), 150);
    const y = existing[0]?.position.y ?? 120;
    const added: CanvasNodeData[] = [];
    for (const turn of turns) {
        if (turn.role !== "assistant" || turn.mode !== "text" || turn.status !== "done" || !turn.content.trim()) continue;
        const id = `creation-text-${sourceId}-${turn.id}`;
        if (ids.has(id)) continue;
        added.push({
            id, type: CanvasNodeType.Text, title: title.slice(0, 36) || "文本结果",
            createdAt: turn.createdAt, updatedAt: turn.createdAt,
            position: { x, y }, width: 480, height: 420,
            metadata: { content: turn.content, textFormat: "markdown" },
        });
        ids.add(id);
        x += 552;
    }
    return added.length ? [...existing, ...added] : existing;
}
