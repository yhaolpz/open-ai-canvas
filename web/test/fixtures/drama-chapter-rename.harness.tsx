import { afterAll, afterEach, beforeEach, expect, mock, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { DramaChapterRef } from "../../src/services/api/drama";

const dom = new Window({ url: "http://localhost/projects/p1/e/ep1" });
const globals = new Map<string, PropertyDescriptor | undefined>();
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    HTMLBodyElement: dom.HTMLBodyElement,
    HTMLHtmlElement: dom.HTMLHtmlElement,
    Element: dom.Element,
    Node: dom.Node,
    SVGElement: dom.SVGElement,
    ShadowRoot: dom.ShadowRoot,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
    ResizeObserver: class {
        observe() {}
        unobserve() {}
        disconnect() {}
    },
    getComputedStyle: dom.getComputedStyle.bind(dom),
    IS_REACT_ACT_ENVIRONMENT: true,
})) {
    globals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
}

const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { QueryClient, QueryClientProvider, useQuery } = await import("@tanstack/react-query");
const { App, ConfigProvider } = await import("antd");
const { http } = await import("../../src/services/api/request");
const { getDramaEpisode } = await import("../../src/services/api/drama");
const { dramaKeys } = await import("../../src/lib/drama/drama-query-keys");
const { ChapterPickerModal } = await import("../../src/pages/projects/studio/chapter-picker");
const { AddEpisodeModal, SourceEditModal } = await import("../../src/pages/projects/studio/episode-source");

let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;
let client: InstanceType<typeof QueryClient>;
let chapters: DramaChapterRef[];
let patch: ReturnType<typeof spyOn<typeof http, "patch">>;
let failure: Error | undefined;

function EpisodeChapterName() {
    const query = useQuery({ queryKey: dramaKeys.episode("p1", "ep1"), queryFn: () => getDramaEpisode("p1", "ep1") });
    return <output aria-label="剧本章节名称">{query.data?.chapters[0]?.title}</output>;
}

beforeEach(() => {
    chapters = Array.from({ length: 12 }, (_, index) => ({ id: `ch${index + 1}`, title: `原著第${index + 1}章`, position: index, wordCount: 20, reserved: true }));
    failure = undefined;
    host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
    client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    spyOn(http, "get").mockImplementation(async (path) => {
        if (path.endsWith("/chapters")) return { chapters } as never;
        if (path.endsWith("/chapters/ch1")) return { chapter: { ...chapters[0], sourceText: "原文保持不变。" } } as never;
        if (path.endsWith("/episodes/ep1")) return { chapters: [chapters[0]] } as never;
        throw new Error(`Unexpected request: ${path}`);
    });
    patch = spyOn(http, "patch").mockImplementation(async (path, body) => {
        expect(path).toBe("/dramas/p1/chapters/ch1");
        if (failure) throw failure;
        const { title } = body as { title: string };
        chapters = chapters.map((chapter) => (chapter.id === "ch1" ? { ...chapter, title } : chapter));
        return { chapter: { ...chapters[0], sourceText: "原文保持不变。" } } as never;
    });
});

afterEach(async () => {
    await act(async () => root.unmount());
    host.remove();
    client.clear();
    mock.restore();
});

afterAll(() => {
    for (const [key, descriptor] of globals) {
        if (descriptor) Object.defineProperty(globalThis, key, descriptor);
        else Reflect.deleteProperty(globalThis, key);
    }
});

async function settle() {
    await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20));
    });
}

async function mount(modal?: React.ReactNode) {
    await act(async () => {
        root.render(
            <QueryClientProvider client={client}>
                <ConfigProvider theme={{ token: { motion: false } }}>
                    <App>
                        <EpisodeChapterName />
                        {modal ?? <ChapterPickerModal open projectId="p1" defaultPerEpisode={1} onClose={() => {}} onProduced={() => {}} />}
                    </App>
                </ConfigProvider>
            </QueryClientProvider>,
        );
    });
    await settle();
}

function button(text: string) {
    const found = [...document.querySelectorAll("button")].find((element) => element.textContent?.trim() === text);
    expect(found).toBeDefined();
    return found!;
}

async function openRename() {
    const trigger = document.querySelector('button[aria-label="修改章节名称：原著第1章"]') as HTMLButtonElement;
    expect(trigger).not.toBeNull();
    await act(async () => trigger.click());
}

function input() {
    return document.querySelector('input[aria-label="章节名称"]') as HTMLInputElement;
}

async function enterTitle(value: string) {
    await act(async () => {
        Object.getOwnPropertyDescriptor(dom.HTMLInputElement.prototype, "value")!.set!.call(input(), value);
        input().dispatchEvent(new dom.Event("input", { bubbles: true }));
    });
}

async function enterSource(value: string) {
    const field = document.querySelector('textarea[aria-label="本集原文"]') as HTMLTextAreaElement;
    await act(async () => {
        Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(field, value);
        field.dispatchEvent(new dom.Event("input", { bubbles: true }));
    });
}

test("预留长章预览完整，可直接加入制作", async () => {
    const sourceText = "甲".repeat(50_000);
    chapters[0].wordCount = sourceText.length;
    client.setQueryData([...dramaKeys.chapters("p1"), "ch1"], { chapter: { ...chapters[0], sourceText } });
    await mount();
    expect(document.querySelector(".drama-chapter-picker-preview p")?.textContent?.length).toBe(sourceText.length);
    expect(button("加入制作").disabled).toBe(false);
    expect(document.querySelector(".drama-composer-notice")).toBeNull();
});

test("追加共用原文入口，项目总数包含预留章节，识别剧本后提交完整内容", async () => {
    client.setQueryData(dramaKeys.summary("p1"), { production: { wordCount: 20_000, reservedWordCount: 30_000 } });
    const post = spyOn(http, "post").mockResolvedValue({ episode: { id: "ep2", number: 2 } } as never);
    await mount(<AddEpisodeModal open projectId="p1" nextNumber={2} defaultFormat="novel" onClose={() => {}} onAdded={() => {}} />);
    expect([...document.querySelectorAll('[aria-label="素材类型"] [role="radio"]')].map((item) => item.textContent)).toEqual(["剧本或小说原文", "分镜表"]);
    const text = "第2集\n第1场 客厅 内 夜\n△门开了。\n林晚：你来啦。\n顾言：嗯。\n".padEnd(50_000, "甲");
    await enterSource(text + "乙");
    expect(button("添加并开始制作").disabled).toBe(true);
    expect(document.body.textContent).toContain("超出 1 字");
    await enterSource(text);
    expect(button("添加并开始制作").disabled).toBe(false);
    await act(async () => button("添加并开始制作").click());
    await settle();
    expect(post).toHaveBeenCalledTimes(1);
    expect(post.mock.calls[0]?.[1]).toMatchObject({ text, sourceFormat: "script", passthrough: false });
});

test("插入长篇原文保留位置，旧分镜表直通限制仅对分镜表生效", async () => {
    const post = spyOn(http, "post").mockResolvedValue({ episode: { id: "ep2", number: 2 } } as never);
    const onAdded = mock(() => {});
    await mount(<AddEpisodeModal open projectId="p1" nextNumber={2} placement={{ anchorId: "ep1", anchorNumber: 1, position: "after" }} defaultFormat="storyboard" onClose={() => {}} onAdded={onAdded} />);
    const text = "晨羽飞向山谷。".repeat(11_000);
    await enterSource(text);
    expect(button("导入这一集").disabled).toBe(true);
    expect(document.body.textContent).toContain("分镜表最多 6 万字");
    await act(async () => button("剧本或小说原文").click());
    expect(button("插入并开始制作").disabled).toBe(false);
    await act(async () => button("插入并开始制作").click());
    await settle();
    expect(post.mock.calls[0]?.[1]).toMatchObject({ text, sourceFormat: "novel", passthrough: false, anchorEpisodeId: "ep1", position: "after" });
    expect(onAdded).toHaveBeenCalledWith("ep2");
});

test("编辑按替换后项目总数校验，剧本不因原文只有叙述而被改成小说", async () => {
    client.setQueryData(dramaKeys.summary("p1"), { production: { wordCount: 30_020, reservedWordCount: 20_000 } });
    await mount(<SourceEditModal open projectId="p1" episodeId="ep1" chapter={chapters[0]} episodeFormat="script" onClose={() => {}} onSaved={() => {}} />);
    await settle();
    const text = "晨羽".repeat(25_000);
    await enterSource(text + "乙");
    expect(button("保存并重新改编").disabled).toBe(true);
    await enterSource(text);
    expect(button("保存并重新改编").disabled).toBe(false);
    await act(async () => button("保存并重新改编").click());
    await settle();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch.mock.calls[0]?.[1]).toEqual({ text });
});

test("原著章节改名只保存标题，刷新剧本与原文标题并保留全部勾选", async () => {
    client.setQueryData(["drama", "p1", "chapter", "ch1"], { chapter: { ...chapters[0], sourceText: "原文保持不变。" } });
    await mount();
    await act(async () => button("全选").click());
    expect(document.querySelector(".drama-chapter-pick-count b")?.textContent).toBe("12");
    await openRename();
    await enterTitle("  新的章节名称  ");
    await act(async () => button("保存名称").click());
    await settle();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch.mock.calls[0]?.[1]).toEqual({ title: "新的章节名称" });
    expect(document.querySelector(".drama-chapter-picker-preview h3")?.textContent).toContain("新的章节名称");
    expect(document.querySelector('[aria-label="剧本章节名称"]')?.textContent).toBe("新的章节名称");
    expect(document.querySelector(".drama-chapter-pick-count b")?.textContent).toBe("12");
    expect(client.getQueryState(["drama", "p1", "chapter", "ch1"])?.isInvalidated).toBe(true);
    expect(document.querySelector(".drama-chapter-picker-preview p")?.textContent).toBe("原文保持不变。");
});

test("保存失败保留输入和原名称，重试成功后更新", async () => {
    await mount();
    await openRename();
    await enterTitle("重命名草稿");
    failure = new Error("章节保存失败，请重试");
    await act(async () => button("保存名称").click());
    await settle();
    expect(input().value).toBe("重命名草稿");
    expect(input().disabled).toBe(false);
    expect(document.body.textContent).toContain("章节保存失败，请重试");
    expect(document.querySelector(".drama-chapter-picker-preview h3")?.textContent).toContain("原著第1章");
    expect(document.querySelector('[aria-label="剧本章节名称"]')?.textContent).toBe("原著第1章");
    failure = undefined;
    await act(async () => button("保存名称").click());
    await settle();
    expect(patch).toHaveBeenCalledTimes(2);
    expect(document.querySelector('[aria-label="剧本章节名称"]')?.textContent).toBe("重命名草稿");
});

test("空白或未改名不能保存，取消不写入", async () => {
    await mount();
    await openRename();
    expect(button("保存名称").disabled).toBe(true);
    await enterTitle("   ");
    expect(button("保存名称").disabled).toBe(true);
    await act(async () => input().dispatchEvent(new dom.KeyboardEvent("keydown", { key: "Enter", bubbles: true })));
    expect(patch).not.toHaveBeenCalled();
    await enterTitle("未保存名称");
    const dialog = input().closest('[role="dialog"]');
    const cancel = [...dialog!.querySelectorAll("button")].find((element) => element.textContent?.replace(/\s/g, "") === "取消")!;
    await act(async () => cancel.click());
    await settle();
    expect(patch).not.toHaveBeenCalled();
    expect(document.querySelector(".drama-chapter-picker-preview h3")?.textContent).toContain("原著第1章");
});
