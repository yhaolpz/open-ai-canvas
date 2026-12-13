import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("制作台章节改名、合并原文入口、长文追加与编辑", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/drama-chapter-rename.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("7 pass");
    expect(output).toContain("0 fail");
}, 60000);
