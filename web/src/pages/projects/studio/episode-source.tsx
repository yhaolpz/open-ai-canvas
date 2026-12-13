import { useEffect, useRef, useState, type DragEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Checkbox, Input } from "antd";
import { AlertTriangle, FileUp, X } from "lucide-react";

import { AppModal } from "@/components/ui/product/app-modal";
import { dramaSummaryQuery } from "@/lib/drama/drama-summary-query";
import { detectDramaSource, MAX_CHAPTER_WORDS, MAX_PROJECT_CHARS, sourceChars } from "@/lib/drama/novel-parse";
import { readDramaSourceFile } from "@/lib/drama/storyboard-file";
import { addDramaEpisode, getDramaChapter, updateDramaChapter, updateDramaEpisode, type DramaChapterRef, type DramaSourceFormat } from "@/services/api/drama";

import { SOURCE_FORMAT_LABEL } from "../drama-shared";

// 在作品末尾追加原文、插到某一集前后，或修改已有集的原文与素材类型。修改后重新改编才会重写剧本。

const TEXT_FILE = /\.(txt|md|markdown)$/i;
const SHEET_FILE = /\.(csv|tsv|xlsx|json)$/i;

function useTextFile(onText: (text: string, fileName: string) => void) {
    const { message } = App.useApp();
    const inputRef = useRef<HTMLInputElement>(null);
    const read = async (file: File) => {
        const sheet = SHEET_FILE.test(file.name);
        if (!sheet && !TEXT_FILE.test(file.name)) {
            message.warning("支持 TXT、Markdown、Excel (.xlsx)、CSV、TSV 和分镜 JSON");
            return;
        }
        const maxMB = sheet ? 2 : 40;
        if (file.size > maxMB * 1024 * 1024) {
            message.warning(`文件最大 ${maxMB} MB`);
            return;
        }
        try {
            onText(await readDramaSourceFile(file, true), file.name);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "文件读取失败");
        }
    };
    const input = (
        <input
            ref={inputRef}
            type="file"
            accept=".txt,.md,.markdown,.csv,.tsv,.xlsx,.json,text/plain,text/markdown"
            className="hidden"
            onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                if (file) void read(file);
            }}
        />
    );
    return { input, open: () => inputRef.current?.click(), read };
}

function useSourceCount(projectId: string, text: string, passthrough: boolean, replaced = 0) {
    // 复用制作台已有的项目摘要，不另发请求。编辑时只计算替换后的总字数。
    const { data } = useQuery({ ...dramaSummaryQuery(projectId), enabled: false });
    const existing = (data?.production.wordCount ?? 0) + (data?.production.reservedWordCount ?? 0);
    const chars = sourceChars(text.replace(/\r\n/g, "\n"));
    const total = Math.max(0, existing - replaced) + chars;
    const overProject = total > MAX_PROJECT_CHARS && chars > replaced;
    const overSheet = passthrough && chars > MAX_CHAPTER_WORDS;
    const over = overProject || overSheet;
    return {
        invalid: !chars || over,
        counter: (
            <span className={`drama-composer-count ${over ? "is-over" : ""}`}>
                项目原文 {total.toLocaleString("zh-CN")} / {MAX_PROJECT_CHARS / 10_000} 万字
                {overProject ? ` · 超出 ${total - MAX_PROJECT_CHARS} 字` : overSheet ? ` · 分镜表最多 ${MAX_CHAPTER_WORDS / 10_000} 万字` : ""}
            </span>
        ),
    };
}

/** 原文编辑弹窗外壳：左栏放标题、素材类型和格式说明，右侧整块是原文编辑区，可直接拖入文件。 */
function SourceComposer({
    open,
    title,
    subtitle,
    storyboard,
    onStoryboard,
    side,
    text,
    onText,
    loading,
    notice,
    footer,
    onClose,
}: {
    open: boolean;
    title: string;
    subtitle: string;
    storyboard: boolean;
    onStoryboard: (enabled: boolean) => void;
    side?: ReactNode;
    text: string;
    onText: (text: string, fileName?: string) => void;
    loading?: boolean;
    notice?: ReactNode;
    footer: ReactNode;
    onClose: () => void;
}) {
    const [dragOver, setDragOver] = useState(false);
    const file = useTextFile(onText);
    const onDrop = (event: DragEvent<HTMLElement>) => {
        event.preventDefault();
        setDragOver(false);
        const dropped = event.dataTransfer.files?.[0];
        if (dropped) void file.read(dropped);
    };
    return (
        <AppModal open={open} onCancel={onClose} footer={null} title={null} closable={false} flush centered width="min(1120px, calc(100vw - 48px))" rootClassName="drama-root" aria-label={title}>
            <div className="drama-composer">
                <header className="drama-composer-head">
                    <div className="min-w-0">
                        <strong>{title}</strong>
                        <span>{subtitle}</span>
                    </div>
                    <Button type="text" icon={<X className="size-4" />} aria-label="关闭" onClick={onClose} />
                </header>
                <div className="drama-composer-body">
                    <aside className="drama-composer-side thin-scrollbar">
                        {side}
                        <div className="drama-composer-field">
                            <span className="drama-composer-label">素材类型</span>
                            <div className="drama-media-modes" role="radiogroup" aria-label="素材类型">
                                {[false, true].map((sheet) => (
                                    <button type="button" key={String(sheet)} role="radio" aria-checked={sheet === storyboard} className="drama-media-mode" onClick={() => onStoryboard(sheet)}>
                                        <span className="drama-radio" />
                                        <strong>{sheet ? "分镜表" : "剧本或小说原文"}</strong>
                                    </button>
                                ))}
                            </div>
                        </div>
                        {storyboard && (
                            <div className="drama-composer-guide">
                                <ul>
                                    {SOURCE_FORMAT_LABEL.storyboard.guide.map((line) => (
                                        <li key={line}>{line}</li>
                                    ))}
                                </ul>
                            </div>
                        )}
                        <Button block icon={<FileUp className="size-4" />} onClick={file.open}>
                            从文件导入
                        </Button>
                        {!storyboard && <span className="drama-composer-label">TXT 或 Markdown，最大 40 MB</span>}
                        {file.input}
                    </aside>
                    <section
                        className={`drama-composer-editor ${dragOver ? "is-over" : ""}`}
                        onDragOver={(event) => {
                            event.preventDefault();
                            setDragOver(true);
                        }}
                        onDragLeave={() => setDragOver(false)}
                        onDrop={onDrop}
                    >
                        {notice}
                        <Input.TextArea
                            className="drama-composer-text thin-scrollbar"
                            value={loading ? "" : text}
                            disabled={loading}
                            placeholder={loading ? "正在读取原文…" : storyboard ? SOURCE_FORMAT_LABEL.storyboard.placeholder : "或者直接输入剧本或小说原文"}
                            aria-label="本集原文"
                            onChange={(event) => onText(event.target.value)}
                        />
                    </section>
                </div>
                <footer className="drama-composer-foot">{footer}</footer>
            </div>
        </AppModal>
    );
}

/** 插入位置：放到锚点集之前或之后，新集取得的集号就是 nextNumber，后续各集顺延。 */
export type EpisodePlacement = { anchorId: string; anchorNumber: number; position: "before" | "after" };

export function AddEpisodeModal({
    open,
    projectId,
    nextNumber,
    placement,
    defaultFormat,
    defaultPassthrough = true,
    blockedReason,
    onClose,
    onAdded,
}: {
    open: boolean;
    projectId: string;
    nextNumber: number;
    /** 不传时追加到末尾。 */
    placement?: EpisodePlacement;
    defaultFormat: DramaSourceFormat;
    defaultPassthrough?: boolean;
    blockedReason?: string;
    onClose: () => void;
    onAdded: (episodeId: string) => void;
}) {
    const { message } = App.useApp();
    const [title, setTitle] = useState("");
    const [storyboard, setStoryboard] = useState(defaultFormat === "storyboard");
    const [text, setText] = useState("");
    const [passthrough, setPassthrough] = useState(defaultPassthrough);
    const { invalid, counter } = useSourceCount(projectId, text, storyboard && passthrough);
    useEffect(() => {
        if (!open) return;
        setTitle("");
        setText("");
        setStoryboard(defaultFormat === "storyboard");
        setPassthrough(defaultPassthrough);
    }, [defaultFormat, defaultPassthrough, open]);
    const add = useMutation({
        mutationFn: () =>
            addDramaEpisode(projectId, {
                title: title.trim(),
                text,
                sourceFormat: storyboard ? "storyboard" : detectDramaSource(text),
                passthrough: storyboard && passthrough,
                ...(placement ? { anchorEpisodeId: placement.anchorId, position: placement.position } : {}),
            }),
        onSuccess: (detail) => {
            message.success(`原文已${placement ? "插入" : "添加"}，从第 ${detail.episode.number} 集开始制作`);
            onAdded(detail.episode.id);
        },
        onError: (error) => message.error(error instanceof Error ? error.message : placement ? "插入失败" : "添加失败"),
    });
    return (
        <SourceComposer
            open={open}
            title={placement ? `在第 ${placement.anchorNumber} 集${placement.position === "before" ? "前" : "后"}插入原文` : `添加第 ${nextNumber} 集`}
            subtitle={placement ? `从第 ${nextNumber} 集开始，后续集号顺延。` : storyboard ? "已完成的内容保持不变。" : "长文自动分集，已完成的内容保持不变。"}
            storyboard={storyboard}
            onStoryboard={setStoryboard}
            text={text}
            onText={(value, fileName) => {
                setText(value);
                if (fileName && SHEET_FILE.test(fileName)) {
                    setStoryboard(true);
                    setPassthrough(true);
                }
                if (fileName && !title) setTitle(fileName.replace(/\.[^.]+$/, "").slice(0, 60));
            }}
            onClose={onClose}
            side={
                <>
                    <label className="drama-composer-field">
                        <span className="drama-composer-label">集标题</span>
                        <Input value={title} maxLength={60} placeholder={`留空为“第 ${nextNumber} 集”`} aria-label="集标题" onChange={(event) => setTitle(event.target.value)} />
                    </label>
                    {storyboard && (
                        <Checkbox checked={passthrough} onChange={(event) => setPassthrough(event.target.checked)}>
                            直通保真导入
                        </Checkbox>
                    )}
                </>
            }
            notice={
                blockedReason ? (
                    <div className="drama-composer-notice">
                        <AlertTriangle className="size-4 shrink-0" />
                        {blockedReason}
                    </div>
                ) : null
            }
            footer={
                <>
                    {counter}
                    <span className="flex-1" />
                    <Button onClick={onClose}>取消</Button>
                    <Button type="primary" loading={add.isPending} disabled={Boolean(blockedReason) || invalid} onClick={() => add.mutate()}>
                        {storyboard ? "导入这一集" : placement ? "插入并开始制作" : "添加并开始制作"}
                    </Button>
                </>
            }
        />
    );
}

export function SourceEditModal({
    passthrough,
    open,
    projectId,
    episodeId,
    episodeFormat,
    chapter,
    onClose,
    onSaved,
}: {
    open: boolean;
    projectId: string;
    episodeId: string;
    episodeFormat: DramaSourceFormat;
    passthrough?: boolean;
    chapter?: DramaChapterRef;
    onClose: () => void;
    onSaved: (rescript: boolean) => void;
}) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const queryKey = ["drama", projectId, "chapter", chapter?.id || ""];
    const query = useQuery({ queryKey, queryFn: ({ signal }) => getDramaChapter(projectId, chapter!.id, signal), enabled: open && Boolean(chapter), staleTime: 300_000 });
    const original = query.data?.chapter.sourceText || "";
    const [text, setText] = useState("");
    const [format, setFormat] = useState<DramaSourceFormat>(episodeFormat);
    const [rescript, setRescript] = useState(true);
    useEffect(() => {
        if (!open) return;
        setText(original);
        setFormat(episodeFormat);
        setRescript(true);
    }, [episodeFormat, open, original]);
    const { invalid, counter } = useSourceCount(projectId, text, Boolean(passthrough && format === "storyboard"), query.data?.chapter.wordCount ?? chapter?.wordCount);
    const changed = text !== original || format !== episodeFormat;
    const save = useMutation({
        mutationFn: async () => {
            if (chapter && text !== original) await updateDramaChapter(projectId, chapter.id, { text });
            if (format !== episodeFormat) await updateDramaEpisode(projectId, episodeId, { sourceFormat: format });
        },
        onSuccess: () => {
            void queryClient.invalidateQueries({ queryKey });
            message.success(rescript ? "原文已保存，正在按新原文重新改编" : "原文已保存，点“重新改编”后生效");
            onSaved(rescript);
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "保存失败"),
    });
    return (
        <SourceComposer
            open={open}
            title={chapter ? `编辑原文 · ${chapter.title}` : "编辑原文"}
            subtitle="重新改编后，新原文才会用于制作。"
            storyboard={format === "storyboard"}
            onStoryboard={(sheet) => setFormat(sheet ? "storyboard" : episodeFormat === "script" ? "script" : "novel")}
            text={text}
            onText={(value) => setText(value)}
            loading={query.isLoading}
            onClose={onClose}
            footer={
                <>
                    <Checkbox checked={rescript} onChange={(event) => setRescript(event.target.checked)}>
                        保存后重新改编本集
                    </Checkbox>
                    {counter}
                    <span className="flex-1" />
                    <Button onClick={onClose}>取消</Button>
                    <Button type="primary" loading={save.isPending} disabled={!changed || invalid || query.isLoading || query.isError} onClick={() => save.mutate()}>
                        {rescript ? "保存并重新改编" : "保存原文"}
                    </Button>
                </>
            }
        />
    );
}
