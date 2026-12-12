import { afterEach, expect, test } from "bun:test";
import { canvasEditorUrl, openCanvasTab, reserveCanvasTab } from "../src/lib/canvas/editor-tab";

const initial = Object.getOwnPropertyDescriptor(globalThis, "window");
afterEach(() => {
    if (initial) Object.defineProperty(globalThis, "window", initial);
    else Reflect.deleteProperty(globalThis, "window");
});

function fakeTab() {
    const routes: string[] = [];
    const tab = { opener: {} as object | null, closed: false, document: { title: "", body: { textContent: "" } },
        location: { replace: (route: string) => routes.push(route) }, close() { this.closed = true; } };
    let count = 0;
    Object.defineProperty(globalThis, "window", { configurable: true, value: {
        open: (url: string, target: string) => {
            expect(url).toBe("about:blank");
            expect(target).toBe("_blank");
            count++;
            return tab;
        },
    } });
    return { tab, routes, count: () => count };
}

test("canvas tabs preserve the router mount and the entire handoff", () => {
    const path = "/canvas/c42?mode=handoff&conversation=x&asset=1&asset=2";
    expect(canvasEditorUrl(path, "/")).toBe(path);
    expect(canvasEditorUrl(path, "/proxy/13030/")).toBe("/proxy/13030" + path);
    expect(canvasEditorUrl("/teams/a%2Fb/canvas/12?drama=a&dramaFocus=segment%3Ax%3A1", "/")).toContain("/teams/a%2Fb/canvas/12?");
    expect(() => canvasEditorUrl("//unrelated.example/canvas/12")).toThrow();
});

test("a single tab is reserved before saving; success and retries never close or replace it", async () => {
    const { tab, routes, count } = fakeTab();
    const pending = reserveCanvasTab()!;
    expect(count()).toBe(1);
    expect(tab.opener).toBeNull();
    expect(routes).toEqual([]);
    await Promise.resolve();
    pending.show("/canvas/42?conversation=abc&asset=a");
    pending.show("/canvas/other");
    pending.cancel();
    expect(tab.closed).toBeFalse();
    expect(routes).toEqual([canvasEditorUrl("/canvas/42?conversation=abc&asset=a")]);
});

test("cancelling a failed save closes only the unused tab", () => {
    const { tab, routes } = fakeTab();
    reserveCanvasTab()!.cancel();
    expect(tab.closed).toBeTrue();
    expect(routes).toEqual([]);
});

test("new drafts start inside their own editor tab", () => {
    const { routes, count } = fakeTab();
    expect(openCanvasTab("/canvas?mode=new")).toBeTrue();
    expect(count()).toBe(1);
    expect(routes).toEqual([canvasEditorUrl("/canvas?mode=new")]);
});
