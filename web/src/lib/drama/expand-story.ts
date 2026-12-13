import { buildGenerationConfig } from "@/lib/canvas/canvas-project-generation";
import { parseGeneratedStory, PromptTemplateOperation, promptTemplateTaskPlaceholder, shortDramaOutlineVariables } from "@/lib/prompts";
import { runBackendGenerationTask } from "@/services/api/generation-task";
import type { AiConfig } from "@/stores/use-config-store";

export type StorySettings = Omit<Parameters<typeof shortDramaOutlineVariables>[0], "story">;

export const defaultStorySettings: StorySettings = {
    chapterCount: "1",
    wordCount: "300",
    structure: "顺叙",
    perspective: "第三人称",
    tone: "紧张悬疑",
    characterScale: "2–3 人",
    chapterLength: "精简紧凑",
};

export async function expandDramaStory(story: string, settings: StorySettings, config: AiConfig, signal: AbortSignal) {
    const result = await runBackendGenerationTask({
        mode: "text",
        prompt: promptTemplateTaskPlaceholder("短剧大纲"),
        config: buildGenerationConfig(config, undefined, "text"),
        metadata: {
            source: "short-drama-outline",
            promptTemplateOperation: PromptTemplateOperation.ShortDramaOutline,
            promptTemplateVariables: shortDramaOutlineVariables({ ...settings, story: story.trim() }),
        },
        signal,
    });
    let outline;
    try {
        outline = parseGeneratedStory(result.text || "");
    } catch (error) {
        if (error instanceof SyntaxError) throw new Error("分集正文不完整，请减少集数或每章字数后重试。");
        throw error;
    }
    if (!outline.chapters.length) throw new Error("没有生成可用的分集正文，请调整想法后重试。");
    // 统一标题编号，确保保存草稿和再次打开时仍按一章一集识别。
    const text = outline.chapters
        .map(({ title, content }, i) => {
            const label = title
                .replace(/^第\s*[零〇一二两三四五六七八九十\d]+\s*[章节集]\s*[-—:：·.]?\s*/, "")
                .replace(/\s+/g, " ")
                .slice(0, 100);
            return `第 ${i + 1} 集${label ? " " + label : ""}\n${content}`;
        })
        .join("\n\n");
    return { title: outline.title.slice(0, 80), synopsis: outline.synopsis, count: outline.chapters.length, text };
}
