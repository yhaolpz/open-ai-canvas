import { describe, expect, test } from "bun:test";

import { isGuestWorkspacePath } from "../src/lib/guest-workspace";

describe("guest workspace route access", () => {
    test("allows public workspace routes and unified settings without exposing request logs", () => {
        expect(isGuestWorkspacePath("/")).toBe(true);
        expect(isGuestWorkspacePath("/create")).toBe(true);
        expect(isGuestWorkspacePath("/assets")).toBe(false);
        expect(isGuestWorkspacePath("/admin")).toBe(true);
        expect(isGuestWorkspacePath("/settings")).toBe(true);
        expect(isGuestWorkspacePath("/admin/logs")).toBe(false);
        expect(isGuestWorkspacePath("/admin/channels")).toBe(true);
        expect(isGuestWorkspacePath("/admin/channels/models")).toBe(false);
        expect(isGuestWorkspacePath("/create/anything")).toBe(false);
    });

    test("requires authentication for plugin administration and its old shortcut", () => {
        expect(isGuestWorkspacePath("/plugins")).toBe(false);
        expect(isGuestWorkspacePath("/admin/plugins")).toBe(false);
        expect(isGuestWorkspacePath("/admin/plugins/settings")).toBe(false);
    });
});
