import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Button, Input, Select } from "antd";
import { ArrowRight, FileUp, Sparkles } from "lucide-react";
import { defaultStorySettings, expandDramaStory, type StorySettings } from "@/lib/drama/expand-story";
import { MAX_PROJECT_CHARS } from "@/lib/drama/novel-parse";
import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { SOURCE_FORMAT_LABEL } from "./drama-shared";

const modes = {
    idea: { title: "想法或故事梗概", detail: "写下一句话，自动扩写成分集故事" },
    script: SOURCE_FORMAT_LABEL.script,
    novel: SOURCE_FORMAT_LABEL.novel,
};
type EntryMode = keyof typeof modes;
const scriptStep: Record<EntryMode, string> = {
    idea: "改编剧本与分镜",
    script: "拆镜与段提示词",
    novel: "改编剧本与段提示词",
};
type StoryEntry = {
    mode: EntryMode;
    idea: string;
    script: string;
    novel: string;
    settings: StorySettings;
    result?: Awaited<ReturnType<typeof expandDramaStory>>;
};

export function initialStoryEntry(search: URLSearchParams): StoryEntry {
    const source = search.get("source");
    const mode = source === "novel" || source === "script" ? source : search.get("paste") === "1" ? "script" : "idea";
    return { mode, idea: "", script: "", novel: "", settings: defaultStorySettings };
}

const fields: { key: keyof StorySettings; label: string; values: string[]; unit?: string }[] = [
    { key: "chapterCount", label: "集数（章节数量）", values: Array.from({ length: 10 }, (_, i) => String(i + 1)), unit: "集" },
    { key: "wordCount", label: "每章字数", values: ["200", "300", "500", "800", "1000", "1500"], unit: "字" },
    { key: "chapterLength", label: "章节篇幅", values: ["精简紧凑", "详略适中", "细节丰富"] },
    { key: "characterScale", label: "角色规模", values: ["1 人", "2–3 人", "4–6 人", "7–10 人"] },
    { key: "structure", label: "叙事结构", values: ["顺叙", "倒叙", "三幕式", "多线并行", "环形"] },
    { key: "perspective", label: "叙事视角", values: ["第三人称", "第一人称", "多角色交替"] },
    { key: "tone", label: "整体基调", values: ["温暖治愈", "轻松幽默", "紧张悬疑", "浪漫甜宠", "热血励志", "现实冷峻", "悲情虐心"] },
];

export function DramaStoryEntry({
    entry,
    onChange,
    onContinue,
    onFile,
    preview,
}: {
    entry: StoryEntry;
    onChange: (entry: StoryEntry) => void;
    onContinue: (text: string, format: "novel" | "script", storyTitle?: string) => void;
    onFile: (file: File, format: "novel" | "script") => void;
    preview: boolean;
}) {
    const { mode, settings, result } = entry;
    const [dragOver, setDragOver] = useState(false);
    const fileInput = useRef<HTMLInputElement>(null);
    const request = useRef<AbortController | null>(null);
    const [editingIdea, setEditingIdea] = useState(false);
    const config = useEffectiveConfig();
    const maxOutput = useMemo(() => modelCapabilityConfigFor(config, config.textModel).text?.maxOutputTokens, [config]);
    const targetWords = Number(settings.chapterCount) * Number(settings.wordCount);
    // 沿用上下文预算的中文估算，仅作提示，实际输出长度取决于模型。
    const mayTruncate = maxOutput && targetWords * 1.5 > maxOutput;
    useEffect(() => () => request.current?.abort(), []);
    const expand = useMutation({
        mutationFn: async () => {
            request.current = new AbortController();
            return expandDramaStory(entry.idea, settings, config, request.current.signal);
        },
        retry: false,
        onSuccess: (value) => {
            setEditingIdea(false);
            onChange({ ...entry, result: value });
        },
    });
    const pending = expand.isPending;
    const source = modes[mode];

    return (
        <div className="drama-compose-formats grid gap-5">
            <div className="drama-media-modes is-row" role="radiogroup" aria-label="素材类型">
                {(Object.keys(modes) as EntryMode[]).map((key) => (
                    <button key={key} type="button" className="drama-media-mode" role="radio" aria-checked={mode === key} disabled={pending} onClick={() => onChange({ ...entry, mode: key })}>
                        <span className="drama-radio" />
                        <span>
                            <strong>{modes[key].title}</strong>
                            <span>{modes[key].detail}</span>
                        </span>
                    </button>
                ))}
            </div>
            {mode === "idea" ? (
                result && !editingIdea ? (
                    <section className="grid gap-3" aria-label="扩写结果">
                        <h2 className="text-lg font-semibold">{result.title}</h2>
                        <p className="text-sm text-foreground/65">{result.synopsis}</p>
                        {result.count !== Number(settings.chapterCount) && (
                            <p role="alert">
                                预计 {settings.chapterCount} 集，实际生成了 {result.count} 集。可以直接编辑分集正文，或返回调整想法。
                            </p>
                        )}
                        <Input.TextArea aria-label="分集正文" rows={12} value={result.text} onChange={(event) => onChange({ ...entry, result: { ...result, text: event.target.value } })} />
                        <div className="flex flex-wrap justify-between gap-2">
                            <Button onClick={() => setEditingIdea(true)}>返回调整想法</Button>
                            <Button type="primary" size="large" disabled={!result.text.trim()} onClick={() => onContinue(result.text, "novel", result.title)}>
                                进入制作设置
                                <ArrowRight className="size-4" />
                            </Button>
                        </div>
                    </section>
                ) : (
                    <section className="grid gap-4" aria-label="故事扩写">
                        <h2 className="text-lg font-semibold">从一个想法或故事梗概开始</h2>
                        <Input.TextArea
                            aria-label="想法或故事梗概"
                            placeholder="写下一句话，或粘贴已有的故事梗概。比如，一家只在雨夜营业的照相馆，能拍到顾客十年后的模样。"
                            value={entry.idea}
                            rows={5}
                            disabled={pending}
                            onChange={(event) => onChange({ ...entry, idea: event.target.value })}
                        />
                        <div className="grid gap-3 rounded-xl border border-foreground/10 bg-foreground/[0.02] p-4">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <h3 className="font-medium">短剧大纲</h3>
                                <span className="text-sm text-foreground/60">
                                    每章一集，共 {settings.chapterCount} 集，约 {targetWords} 字
                                </span>
                            </div>
                            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                                {fields.map(({ key, label, values, unit }) => (
                                    <label className="drama-step-field min-w-0" key={key}>
                                        <span className="drama-step-caption">{label}</span>
                                        <Select
                                            aria-label={label}
                                            className="w-full"
                                            disabled={pending}
                                            value={settings[key]}
                                            options={values.map((value) => ({ label: unit ? `${value} ${unit}` : value, value }))}
                                            onChange={(value) => onChange({ ...entry, settings: { ...settings, [key]: value } })}
                                        />
                                    </label>
                                ))}
                            </div>
                        </div>
                        {mayTruncate ? (
                            <p role="status" className="text-sm text-[var(--drama-warn)]">
                                当前篇幅可能超出模型单次输出长度，建议减少集数或每章字数。
                            </p>
                        ) : null}
                        {expand.isError && (
                            <p role="alert" className="text-sm text-[var(--drama-err)]">
                                {expand.error.message}
                            </p>
                        )}
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            {result ? (
                                <Button disabled={pending} onClick={() => setEditingIdea(false)}>
                                    查看上次扩写
                                </Button>
                            ) : (
                                <span className="text-sm text-foreground/60">{preview ? "登录后即可扩写故事。" : "扩写后可编辑分集正文，再选择制作方式。"}</span>
                            )}
                            <Button type="primary" size="large" icon={<Sparkles className="size-4" />} loading={pending} disabled={preview || !entry.idea.trim()} onClick={() => expand.mutate()}>
                                {pending ? "正在扩写…" : `扩写为 ${settings.chapterCount} 集`}
                            </Button>
                        </div>
                    </section>
                )
            ) : (
                <section
                    className="grid gap-4"
                    onDragOver={(event) => {
                        if (event.dataTransfer.types.includes("Files")) {
                            event.preventDefault();
                            setDragOver(true);
                        }
                    }}
                    onDragLeave={() => setDragOver(false)}
                    onDrop={(event) => {
                        event.preventDefault();
                        setDragOver(false);
                        const file = event.dataTransfer.files?.[0];
                        if (file) onFile(file, mode);
                    }}
                >
                    <div className={`drama-drop !min-h-0 !gap-2 !py-5 ${dragOver ? "is-over" : ""}`}>
                        <h2>拖入{source.title}文件，剩下的交给流水线</h2>
                        <p>支持 TXT 或 Markdown，GBK / UTF-8 编码，单个文件最大 40 MB。每个项目最多导入 {MAX_PROJECT_CHARS / 10_000} 万字，含预留章节。模型按所选章节分批处理。</p>
                        <p>{mode === "novel" ? "用“第 N 章”标记章节。每章最多 1.2 万字，超长章节会自动拆分。对白可摘取原文或口语化改编。" : "用“第 N 集”标记分集，每集最多 1.2 万字。超长请拆成多集，原文台词会用于校对。"}</p>
                        <Button icon={<FileUp className="size-4" />} onClick={() => fileInput.current?.click()}>
                            选择{source.title}文件
                        </Button>
                        <input
                            type="file"
                            ref={fileInput}
                            className="hidden"
                            accept=".txt,.md,.markdown,text/plain,text/markdown"
                            onChange={(event) => {
                                const file = event.target.files?.[0];
                                if (file) onFile(file, mode);
                                event.target.value = "";
                            }}
                        />
                    </div>
                    <label className="grid gap-2">
                        <strong>直接输入或粘贴{source.title}</strong>
                        <Input.TextArea aria-label={source.title} value={entry[mode]} rows={7} onChange={(event) => onChange({ ...entry, [mode]: event.target.value })} placeholder={SOURCE_FORMAT_LABEL[mode].placeholder} />
                    </label>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-sm text-foreground/60">可以只放第 1 集，之后在制作台逐集追加。</span>
                        <Button type="primary" size="large" disabled={!entry[mode].trim()} onClick={() => onContinue(entry[mode], mode)}>
                            解析正文
                            <ArrowRight className="size-4" />
                        </Button>
                    </div>
                </section>
            )}
            <div className="drama-drop-steps !mt-0" role="group" aria-label="短剧制作流程">
                {[mode === "idea" ? "扩写分集故事" : "解析分集", "建立角色、道具与场景", scriptStep[mode], "按剧情段生成视频", "合成成片"].map((step, index) => (
                    <span key={step}>
                        <b>{index + 1}</b>
                        {step}
                    </span>
                ))}
            </div>
        </div>
    );
}
