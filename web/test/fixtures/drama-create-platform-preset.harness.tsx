import { afterAll, afterEach, beforeEach, expect, test } from "bun:test";
import { Window } from "happy-dom";
import type { CreateDramaInput, DramaDraft, DramaModels } from "@/services/api/drama";
import type { DramaRecommendedSettingsPreset } from "@/services/api/drama-settings-presets";

const dom = new Window({ url: "http://localhost/projects/new" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    localStorage: dom.localStorage,
    HTMLElement: dom.HTMLElement,
    HTMLBodyElement: dom.HTMLBodyElement,
    HTMLHtmlElement: dom.HTMLHtmlElement,
    HTMLInputElement: dom.HTMLInputElement,
    Element: dom.Element,
    Node: dom.Node,
    SVGElement: dom.SVGElement,
    ShadowRoot: dom.ShadowRoot,
    Event: dom.Event,
    CustomEvent: dom.CustomEvent,
    MouseEvent: dom.MouseEvent,
    ResizeObserver: dom.ResizeObserver,
    getComputedStyle: dom.getComputedStyle.bind(dom),
    IS_REACT_ACT_ENVIRONMENT: true,
}))
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });

const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { MemoryRouter, Route, Routes } = await import("react-router");
const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
const { App, ConfigProvider } = await import("antd");
const { default: DramaCreatePage } = await import("@/pages/projects/create");
const { default: DramaListPage } = await import("@/pages/projects");
const { workspaceRoutePages } = await import("@/lib/workspace-route-modules");
const { defaultConfig, createModelChannel, normalizeConfigSnapshot, useConfigStore } = await import("@/stores/use-config-store");
const { DEFAULT_STORYBOARD } = await import("@/lib/drama/storyboard");
const { apiClient } = await import("@/services/api/request");
const { useUserStore } = await import("@/stores/use-user-store");

const sourceText = "第一章 归家\n灯还亮着。小周问，你还在等我？店主说，坐。";
const recommended: DramaRecommendedSettingsPreset = {
    id: "dialogue",
    name: "对白驱动",
    description: "按现场对白和动作定节奏。",
    settings: {
        episodeSeconds: 80,
        novelDialogueMode: "adapted",
        episodeMode: "chapter",
        chaptersPerEpisode: 1,
        reviewMode: "every",
        mediaMode: "manual",
        videoContinuity: "scene_tail",
        soundMode: "on_set",
        storyboard: { ...DEFAULT_STORYBOARD, cameraMotion: 3 },
        bibleSkill: { skillId: "zen-drama-assets", skillName: "Zen 资产", path: "SKILL.md" },
        scriptSkill: { skillId: "zen-drama-storyboard", skillName: "Zen 调度", path: "SKILL.md" },
    },
};
const models: DramaModels = { text: { logicalModelId: "account-text" }, image: { logicalModelId: "account-image" }, video: { logicalModelId: "account-video" } };
const draft: DramaDraft = {
    projectId: "draft-one",
    name: "旧项目",
    sourceFormat: "novel",
    selectedChapters: [0],
    chapterCount: 1,
    form: { sourceText },
    budgetMicrocredits: 32_000_000,
    settings: {
        ...recommended.settings,
        aspectRatio: "16:9",
        language: "粤语",
        styleName: "",
        stylePrompt: "",
        assets: { mode: "custom", characterPrompt: "按时代服饰", scenePrompt: "场景参考", characterRatio: "4:3" },
        episodeSeconds: 56,
        novelDialogueMode: "verbatim",
        episodeMode: "auto",
        scriptSkill: undefined,
        worldNotes: "只使用自然光",
        storyboard: { ...DEFAULT_STORYBOARD, cameraMotion: 8 },
        models: { ...models, text: { logicalModelId: "saved-text" } },
        concurrency: 2,
        referenceLimit: 4,
    },
};
const recommendedPath = "/dramas/settings-presets/recommended";
const fetched: string[] = [];
const submitted: CreateDramaInput[] = [];
const tasks: unknown[] = [];
let hasProject: boolean;
let outline: string | Promise<string>;
let failReading: boolean;
let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;
let client: InstanceType<typeof QueryClient>;

beforeEach(() => {
    failReading = false;
    hasProject = false;
    tasks.length = 0;
    outline = "";
    fetched.length = submitted.length = 0;
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    useUserStore.setState({ user: { id: "member", username: "member", displayName: "成员", role: "user", status: "active" }, hydrated: true });
    apiClient.defaults.adapter = async (request) => {
        const respond = (data: unknown) => ({ status: 200, statusText: "OK", headers: {}, config: request, data: { code: 0, data, msg: "" } });
        const path = request.url ?? "";
        fetched.push(path);
        if (path === "/dramas" && request.method === "get") {
            const items = hasProject ? [{ project: { id: "existing", name: "已保存的短剧", updatedAt: "2026-01-01T00:00:00Z" }, status: "draft", episodeCount: 0 }] : [];
            return respond({ items, total: items.length, statusCounts: { all: items.length } });
        }
        if (path === "/tasks" && request.method === "post") {
            tasks.push(JSON.parse(request.data));
            return respond({ id: "outline", type: "canvas_text", status: "queued" });
        }
        if (path === "/tasks/outline") return respond({ id: "outline", type: "canvas_text", status: "succeeded", resultJson: JSON.stringify({ text: await outline }) });
        if (path === recommendedPath) {
            if (failReading) throw new Error("推荐读取失败");
            return respond(recommended);
        }
        if (path === "/dramas/models") return respond({ defaults: models, options: { text: [], image: [], video: [{ choice: models.video, label: "账号视频", tailFrameChain: true, videoRatios: ["9:16", "16:9"] }] } });
        if (path === "/dramas/asset-schemes") return respond({ schemes: [{ mode: "fourview", name: "四视图", ratio: "4:3", characterPrompt: "人物设定" }], scenePrompt: "场景参考", propPrompt: "道具参考" });
        if (path === "/skills/recommendations") return respond({ industries: [] });
        if (path === "/dramas/estimate") return respond({ episodes: 1, shots: 12, maxMicrocredits: 10_000_000 });
        if (path === "/dramas/draft-one/draft" && request.method === "get") return respond(draft);
        if (path === "/dramas" || path === "/dramas/draft-one/draft") {
            submitted.push(JSON.parse(request.data));
            return respond({ project: { id: "draft-one" }, production: {}, episodes: [] });
        }
        throw new Error(`Unexpected request ${request.method} ${path}`);
    };
});
afterEach(async () => {
    await act(async () => root.unmount());
    client.clear();
    host.remove();
});
afterAll(() => dom.happyDOM.abort());

async function settle() {
    await act(async () => void (await Bun.sleep(20)));
}

async function openPage(editDraft = false, withSource = true, route?: string) {
    if (route === "/projects") await workspaceRoutePages.projectCreate.preload();
    const entry = route ?? (editDraft ? "/projects/new?draft=draft-one" : { pathname: "/projects/new", state: withSource ? { prefill: { sourceFormat: "novel", text: sourceText, name: "新短剧" } } : null });
    await act(async () =>
        root.render(
            <QueryClientProvider client={client}>
                <ConfigProvider theme={{ token: { motion: false } }}>
                    <App>
                        <MemoryRouter initialEntries={[entry]}>
                            <Routes>
                                <Route path="/projects" element={<DramaListPage />} />
                                <Route path="/projects/new" element={<DramaCreatePage />} />
                                <Route path="/projects/:id" element={<div>制作台</div>} />
                            </Routes>
                        </MemoryRouter>
                    </App>
                </ConfigProvider>
            </QueryClientProvider>,
        ),
    );
    await settle();
    await settle();
}

async function click(label: string) {
    const button = Array.from(host.querySelectorAll("button")).find((item) => item.textContent?.trim().startsWith(label));
    expect(button).toBeDefined();
    expect(button!.disabled).toBe(false);
    await act(async () => button!.click());
    await settle();
}

function textArea(label: string) {
    return host.querySelector<HTMLTextAreaElement>(`textarea[aria-label="${label}"]`)!;
}

function expectProductionSteps(first: string, third: string) {
    const steps = [...host.querySelectorAll('[aria-label="短剧制作流程"] > span')].map((node) => node.textContent);
    expect(steps).toEqual([`1${first}`, "2建立角色、道具与场景", `3${third}`, "4按剧情段生成视频", "5合成成片"]);
}

async function fill(label: string, text: string) {
    await act(async () => {
        const field = textArea(label);
        Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(field, text);
        field.dispatchEvent(new dom.Event("input", { bubbles: true }));
    });
}

const sampleStory = "一家只在雨夜营业的照相馆，能拍到顾客十年后的模样。";
test("空作品库预填示例，剧本和小说使用同一上传和输入区", async () => {
    await openPage(false, false, "/projects");
    const source = "剧本或小说原文";
    expect([...host.querySelectorAll('[aria-label="素材类型"] strong')].map((node) => node.textContent)).toEqual(["想法或故事梗概", source]);
    expect(textArea("想法或故事梗概").value).toBe(sampleStory);
    expect(host.querySelectorAll('[role="combobox"]')).toHaveLength(7);
    expect(host.textContent).toContain("共 1 集，约 300 字");
    expectProductionSteps("扩写分集故事", "改编剧本与分镜");
    await fill("想法或故事梗概", "");
    await click(source);
    expect(host.querySelectorAll('input[type="file"]')).toHaveLength(1);
    expect(host.textContent).toContain("单个文件最大 40 MB，每个项目最多导入 10 万字");
    expect(host.textContent).toContain("或者直接输入剧本或小说原文");
    expect(host.textContent).not.toMatch(/GBK|UTF-8|1\.2 万字|校对/);
    expectProductionSteps("解析分集", "改编剧本与分镜");
    expect(textArea(source).value).toBe("");
    const script = "第一集 归家\n小周：妈，我回来了。";
    await fill(source, script);
    await click("想法或故事梗概");
    expect(textArea("想法或故事梗概").value).toBe("");
    await click(source);
    expect(textArea(source).value).toBe(script);
    await click("解析正文");
    expect(host.textContent).toContain("制作路线");
    expect(host.querySelector('[aria-label="素材类型"]')).toBeNull();
    expect(tasks).toHaveLength(0);
    await click("保存为草稿");
    expect(submitted[0]).toMatchObject({ sourceFormat: "script", draft: { sourceText: script } });
});

test("默认示例按紧张悬疑扩写一集，等待时显示文字并阻止重复提交", async () => {
    const channel = createModelChannel({ id: "story", scope: "system", models: ["writer"], modelCosts: [{ model: "writer", capability: "text", logicalModelId: "account-text", billingMode: "fixed_request", unitPriceMicrocredits: 0 }] });
    useConfigStore.setState({ config: normalizeConfigSnapshot({ config: { ...defaultConfig, channels: [channel] } }).config });
    await openPage(false, false);
    const response = Promise.withResolvers<string>();
    outline = response.promise;
    expect(host.textContent).toContain("紧张悬疑");
    expect(tasks).toHaveLength(0);
    await click("扩写为 1 集");
    expect(tasks).toHaveLength(1);
    expect(tasks[0]).toMatchObject({ input: { metadata: { promptTemplateVariables: { 用户故事: sampleStory, 章节数量: "1", 整体基调: "紧张悬疑" } } } });
    const busy = host.querySelector<HTMLButtonElement>('button[aria-busy="true"]')!;
    expect(busy.textContent).toContain("扩写中…");
    expect(busy.classList.contains("ant-btn-loading")).toBe(false);
    expect(busy.disabled).toBe(true);
    await act(async () => busy.click());
    expect(tasks).toHaveLength(1);
    await act(async () => response.resolve(JSON.stringify({ title: "雨夜", synopsis: "照相馆", chapters: [{ title: "夜访", content: "雨夜，一个人敲响了门。" }] })));
    await settle();
    expect(host.textContent).not.toContain("扩写中…");
    expect(textArea("分集正文").value).toContain("雨夜，一个人敲响了门。");
});

test("10 万字无标题小说自动拆分，所有章节原文完整保留", async () => {
    await openPage(false, false, "/projects/new?source=novel");
    const text = "晨羽".repeat(50_000);
    await fill("剧本或小说原文", text);
    await click("解析正文");
    await click("保存为草稿");
    const input = submitted[0];
    expect(input.episodeMode).toBe("auto");
    expect(input.chapters.map((chapter) => chapter.text).join("")).toBe(text);
    expect(input.chapters.every((chapter) => chapter.text.length <= 12_000)).toBe(true);
    expect(input.selectedChapters).toHaveLength(10);
    expect(tasks).toHaveLength(0);
});

test("第 100001 字在未选中的剧本分集里也会阻止保存", async () => {
    await openPage(false, false, "/projects/new?source=script");
    await fill("剧本或小说原文", Array.from({ length: 11 }, (_, i) => `第${i + 1}集\n${i === 10 ? "乙" : "甲".repeat(10_000)}`).join("\n"));
    await click("解析正文");
    expect(host.textContent).toContain("原文合计超过 10 万字");
    const save = Array.from(host.querySelectorAll("button")).find((item) => item.textContent?.trim().startsWith("保存为草稿"));
    expect(save?.disabled).toBe(true);
    expect(submitted).toHaveLength(0);
    expect(tasks).toHaveLength(0);
});

test("已有作品优先显示列表，可从新建短剧进入想法", async () => {
    hasProject = true;
    await openPage(false, false, "/projects");
    expect(host.textContent).toContain("已保存的短剧");
    expect(textArea("想法或故事梗概")).toBeNull();
    await click("新建短剧");
    await settle();
    expect(textArea("想法或故事梗概")).toBeTruthy();
});

test("小说入口直接接受文件并按小说解析", async () => {
    await openPage(false, false, "/projects/new?source=novel");
    expect(textArea("剧本或小说原文")).toBeTruthy();
    const fileInput = host.querySelector("input[type=file]")!;
    await act(async () => {
        Object.defineProperty(fileInput, "files", { value: [new File([sourceText], "雨夜.txt")] });
        fileInput.dispatchEvent(new dom.Event("change", { bubbles: true }));
    });
    await settle();
    await click("保存为草稿");
    expect(submitted[0]).toMatchObject({ name: "雨夜", sourceFormat: "novel", draft: { sourceText } });
});

test("从想法提交项目短剧大纲，先编辑正文，按每章一集导入短章", async () => {
    const channel = createModelChannel({ id: "story", scope: "system", models: ["writer"], modelCosts: [{ model: "writer", capability: "text", logicalModelId: "account-text", billingMode: "fixed_request", unitPriceMicrocredits: 0 }] });
    useConfigStore.setState({ config: normalizeConfigSnapshot({ config: { ...defaultConfig, channels: [channel] } }).config });
    await openPage(false, false);
    await fill("想法或故事梗概", "  小周回家了。  ");
    const count = host.querySelector('[aria-label="集数（章节数量）"]')!;
    await act(async () => count.dispatchEvent(new MouseEvent("mousedown", { bubbles: true })));
    const choice = [...document.querySelectorAll<HTMLElement>(".ant-select-item-option")].find((item) => item.title === "2 集");
    expect(choice).toBeTruthy();
    await act(async () => choice!.click());
    const tone = host.querySelector('[aria-label="整体基调"]')!;
    await act(async () => tone.dispatchEvent(new MouseEvent("mousedown", { bubbles: true })));
    const warm = [...document.querySelectorAll<HTMLElement>(".ant-select-item-option")].find((item) => item.title === "温暖治愈");
    expect(warm).toBeTruthy();
    await act(async () => warm!.click());
    outline = JSON.stringify({
        title: "雨夜",
        synopsis: "回家路上",
        chapters: [
            { title: "第一章：归家", content: "小周推开门。" },
            { title: "留灯", content: "灯还亮着。" },
        ],
    });
    await click("扩写为 2 集");
    expectProductionSteps("扩写分集故事", "改编剧本与分镜");
    expect(tasks).toHaveLength(1);
    expect(tasks[0]).toMatchObject({
        type: "canvas_text",
        logicalModelId: "account-text",
        input: {
            metadata: {
                promptTemplateOperation: "short_drama_outline",
                promptTemplateVariables: { 用户故事: "小周回家了。", 章节数量: "2", 每章字数: "300", 叙事结构: "顺叙", 叙事视角: "第三人称", 整体基调: "温暖治愈", 角色规模: "2–3 人", 章节篇幅: "精简紧凑" },
            },
        },
    });
    expect(textArea("分集正文").value).toBe("第 1 集 归家\n小周推开门。\n\n第 2 集 留灯\n灯还亮着。");
    expect(submitted).toHaveLength(0);
    await fill("分集正文", textArea("分集正文").value + "母亲在等他。");
    await click("返回调整想法");
    expect(textArea("想法或故事梗概").value.trim()).toBe("小周回家了。");
    outline = '{"chapters":[]}';
    await click("扩写为 2 集");
    expect(host.textContent).toContain("没有生成可用的分集正文");
    expect(host.textContent).not.toContain("扩写中…");
    expect([...host.querySelectorAll("button")].find((item) => item.textContent?.includes("扩写为 2 集"))?.disabled).toBe(false);
    expect(tasks).toHaveLength(2);
    await click("查看上次扩写");
    expect(textArea("分集正文").value).toContain("母亲在等他。");
    await click("进入制作设置");
    await click("保存为草稿");
    expect(submitted[0]).toMatchObject({
        start: false,
        name: "雨夜",
        sourceFormat: "novel",
        episodeMode: "chapter",
        settings: { chaptersPerEpisode: 1, novelDialogueMode: "adapted" },
        chapters: [
            { title: "第 1 集 归家", text: "小周推开门。" },
            { title: "第 2 集 留灯", text: "灯还亮着。母亲在等他。" },
        ],
    });
});

test("新建显示推荐来源，可改审阅方式，刷新推荐后保留编辑", async () => {
    await openPage();
    expect(host.textContent).toContain(recommended.name);
    expect(host.querySelector('input[aria-label="预算上限"]')).toBeNull();
    await click("先看样片");
    const script = Array.from(host.querySelectorAll(".drama-pskill-current")).find((field) => field.textContent?.includes("Zen 调度"));
    const clear = script?.querySelector<HTMLButtonElement>('button[aria-label="不使用技能"]');
    expect(clear).toBeDefined();
    await act(async () => clear!.click());
    await act(async () => {
        await client.invalidateQueries({ queryKey: ["drama-recommended-settings-preset"] });
    });
    await click("开始制作第 1 集样片");
    expect(submitted).toHaveLength(1);
    expect(submitted[0]).toMatchObject({ settings: { ...recommended.settings, scriptSkill: null, mediaMode: "auto", reviewMode: "sample", models }, budgetMicrocredits: 0 });
});

test("保留旧草稿的分镜、模型和留空技能，镜像提交不携带旧积分预算", async () => {
    failReading = true;
    await openPage(true);
    expect(host.textContent).toContain("编辑草稿");
    expect(fetched).not.toContain(recommendedPath);
    await click("保存为草稿");
    expect(submitted[0]).toMatchObject({
        settings: { episodeSeconds: 56, novelDialogueMode: "verbatim", episodeMode: "auto", storyboard: draft.settings.storyboard, models: draft.settings.models, worldNotes: draft.settings.worldNotes, referenceLimit: 4, concurrency: 2 },
        budgetMicrocredits: 0,
    });
    expect(submitted[0].settings?.scriptSkill).toBeUndefined();
});

test("首次读取推荐失败可以重试，空白入口也显示推荐名称", async () => {
    failReading = true;
    await openPage(false, false);
    expect(host.textContent).toContain("平台推荐方案暂时不可用");
    failReading = false;
    await click("重新读取");
    expect(host.textContent).toContain(`平台推荐 · ${recommended.name}`);
    expect(fetched.filter((path) => path === recommendedPath)).toHaveLength(2);
});
