import { describe, expect, test } from "bun:test";

import { resolveAddNodeMenuCommands, type AddNodeMenuContext } from "../src/lib/canvas/tool-registry";

describe("普通画布添加菜单", () => {
    test("添加节点不再提供世界引擎，仍可添加分镜", () => {
        for (const workspaceMode of ["simple", "professional"] as const) {
            const commands = resolveAddNodeMenuCommands({ workspaceMode, isProjectLinked: false, handlers: {} as AddNodeMenuContext["handlers"] });
            expect(commands.some((item) => item.id === "previs" || item.label === "世界引擎")).toBe(false);
            expect(commands.some((item) => item.id === "script")).toBe(true);
        }
    });

    test("双击新建在未关联项目时也包含角色卡", () => {
        const commands = resolveAddNodeMenuCommands({
            workspaceMode: "professional",
            isProjectLinked: false,
            handlers: {} as AddNodeMenuContext["handlers"],
        });
        const character = commands.find((command) => command.id === "project-character");
        expect(character?.label).toBe("角色卡");
        expect(character?.section).toBe("node");
    });
});
