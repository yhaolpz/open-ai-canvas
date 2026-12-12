import { expect, test } from "bun:test";
import { appendCreationTexts } from "../src/lib/canvas/creation-text-handoff";

const message = { id: "m1", role: "assistant", mode: "text", status: "done", content: "花店开门", createdAt: "2026-12-12T10:05:00Z" };
const append = (items: ReturnType<typeof appendCreationTexts>, turns = [message]) => appendCreationTexts(items, turns, "分镜", "c1");
test("only completed text replies become editable canvas nodes", () => {
    const nodes = append([], [message, { ...message, id: "m2", role: "user" }, { ...message, id: "m3", mode: "video" }, { ...message, id: "m4", status: "failed" }]);
    expect(nodes).toHaveLength(1);
    expect(nodes[0].metadata?.content).toBe(message.content);
    expect(nodes[0].type).toBe("text");
});
test("reopening preserves edits and only appends the next reply", () => {
    const first = append([]);
    first[0].metadata!.content = "修改后的分镜";
    expect(append(first)).toBe(first);
    const next = append(first, [message, { ...message, id: "m2", content: "铜铃响起" }]);
    expect(next.map((node) => node.metadata?.content)).toEqual(["修改后的分镜", "铜铃响起"]);
    expect(next[1].position.x).toBeGreaterThan(next[0].position.x + next[0].width);
});
