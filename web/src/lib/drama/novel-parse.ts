import { splitTextIntoChapters } from "@/lib/canvas/canvas-document";

// 小说导入只在浏览器内做结构化预览：拆章、清理网文平台噪音、标出需要人工确认的异常。
// 改编、拆集和建档全部交给服务端流水线。

export type ParsedChapter = { title: string; text: string; words: number };

export type NovelIssue = { kind: "no_heading" | "split_long" | "empty" | "duplicate" | "noise" | "short"; message: string };

export type NovelAnalysis = { chapters: ParsedChapter[]; issues: NovelIssue[]; sourceLength?: number; words: number; removedNoiseLines: number };

export const MAX_CHAPTER_WORDS = 60_000;
export const MAX_PROJECT_CHARS = 100_000;
const FALLBACK_CHUNK_WORDS = 3_000;
const MAX_CHAPTERS = 3_000;
const SHORT_CHAPTER_WORDS = 300;

// 网文站点常见的插入语：网址、求票、作者有话说、广告等，只匹配整行。
const NOISE_PATTERNS = [
    /^\s*(?:https?:\/\/|www\.)\S+\s*$/i,
    /(?:求|跪求)(?:月票|推荐票|订阅|收藏|打赏)/,
    /^\s*(?:本章完|未完待续|（?本章未完.*）?)\s*$/,
    /^\s*(?:作者有话说|PS[:：]|ps[:：])/,
    /(?:手机阅读|最新章节|首发|笔趣阁|起点中文网|纵横中文网|免费阅读)/,
];

export function wordCount(text: string) {
    return sourceChars(text.replace(/\s+/g, ""));
}

function stripNoise(text: string) {
    let removed = 0;
    const lines = text.split("\n").filter((line) => {
        const noisy = line.trim().length < 80 && NOISE_PATTERNS.some((pattern) => pattern.test(line));
        if (noisy) removed++;
        return !noisy;
    });
    return {
        text: lines
            .join("\n")
            .replace(/\n{3,}/g, "\n\n")
            .trim(),
        removed,
    };
}

/** 仅用于自动分集。优先保留完整段落，其次保留整句，无标点时按 Unicode 码点切。 */
function chunkByParagraph(text: string, target: number) {
    const chunks: string[] = [];
    let start = 0;
    while (start < text.length) {
        let end = start;
        let paragraph = 0;
        let sentence = 0;
        for (let count = 0; count < target && end < text.length; count++) {
            const char = text[end];
            const quotedEnd = sentence === end && sentence > 0 && '”’」』）"'.includes(char);
            end += (text.codePointAt(end) ?? 0) > 0xffff ? 2 : 1;
            if (char === "\n") paragraph = end;
            if (quotedEnd || "。！？!?…".includes(char) || (char === "." && /\s/.test(text[end]))) sentence = end;
        }
        const cut = end === text.length ? end : paragraph - start >= target / 2 ? paragraph : sentence - start >= target / 2 ? sentence : end;
        const chunk = text.slice(start, cut);
        if (chunk.trim()) {
            const previous = chunks.at(-1);
            if (previous && end === text.length && sourceChars(chunk) < SHORT_CHAPTER_WORDS && sourceChars(previous + chunk) <= EPISODE_SOURCE_CHARS) chunks[chunks.length - 1] = previous + chunk;
            else chunks.push(chunk);
        }
        start = cut;
    }
    return chunks;
}

/** 模型的单次读取窗口。长正文会自动分段。 */
export const EPISODE_SOURCE_CHARS = 12_000;
// 自动拆分按含空白的字符数计算，给短章并入留出余量。
const AUTO_SPLIT_WORDS = 9_000;

/** 与服务端一致的字符数：去掉首尾空白后的全部字符，包括换行与空格。 */
export function sourceChars(text: string) {
    // 大段无换行的正文不展开成数百万个数组元素。
    const value = text.trim();
    let count = 0;
    for (let offset = 0; offset < value.length; count++) offset += (value.codePointAt(offset) ?? 0) > 0xffff ? 2 : 1;
    return count;
}

/** 文件、粘贴和追加共用一套识别规则，优先采用正文里的集、章标记。 */
export function detectDramaSource(raw: string): "script" | "novel" {
    let cues = 0;
    for (const line of raw.slice(0, 16_384).normalize("NFKC").split(/\r?\n/)) {
        const text = line.trim().replace(/^#+\s*/, "");
        const heading = /^第\s*[零〇一二三四五六七八九十百千万两\d]+\s*([集章回场])/.exec(text);
        if (heading) return "章回".includes(heading[1]) ? "novel" : "script";
        if (/^(?:INT\.|EXT\.|内景|外景|场景\s*\d+|[△▲]|旁白:|画外音:)/i.test(text)) return "script";
        if (/^[\p{L}\d·]{1,10}(?:\([^)]{1,20}\))?\s*:\s*\S/u.test(text)) cues++;
    }
    return cues >= 2 ? "script" : "novel";
}

/** 按集导入保留标题、短章和台词，长正文自动切分。 */
export function analyzeNovel(raw: string, options: { perEpisode?: boolean } = {}): NovelAnalysis {
    const normalized = raw.replace(/\r\n?/g, "\n").trim();
    const issues: NovelIssue[] = [];
    // 剧本或按章制作时，人物说出的“求订阅”等也属于原文。
    const cleaned = options.perEpisode ? { text: normalized, removed: 0 } : stripNoise(normalized);
    if (cleaned.removed > 0) issues.push({ kind: "noise", message: `已移除 ${cleaned.removed} 行网址、求票等平台插入语` });

    // 大段单行文本不可能是章节标题，跳过标题识别器中对整行的 Array.from。
    const singleParagraph = cleaned.text.length > FALLBACK_CHUNK_WORDS && !cleaned.text.includes("\n");
    let sections = singleParagraph ? [{ title: "第 1 章", text: cleaned.text }] : splitTextIntoChapters(cleaned.text).map((section) => ({ title: section.title, text: section.plainText }));
    const detectedHeading = sections.length > 1 || sections[0]?.text !== cleaned.text;
    // 保留切分前的正文字数，避免在新片段首尾被 trim 的空白绕过项目上限。
    const sourceLength = sections.reduce((sum, section) => sum + sourceChars(section.text), 0);
    if (sections.length > MAX_CHAPTERS) {
        // 大量微型分集按原顺序打包，标题也保留在正文中。
        sections = chunkByParagraph(cleaned.text, AUTO_SPLIT_WORDS).map((text, index) => ({ title: `第 ${index + 1} 段`, text }));
        issues.push({ kind: "split_long", message: "已按原文顺序整理短段落" });
    } else if (!options.perEpisode && !detectedHeading && wordCount(cleaned.text) > FALLBACK_CHUNK_WORDS * 1.5) {
        let chunks = chunkByParagraph(cleaned.text, FALLBACK_CHUNK_WORDS);
        if (chunks.length > MAX_CHAPTERS) chunks = chunkByParagraph(cleaned.text, AUTO_SPLIT_WORDS);
        sections = chunks.map((text, index) => ({ title: `第 ${index + 1} 段`, text }));
        issues.push({ kind: "no_heading", message: `没有识别到章节标题，已自动切成 ${sections.length} 段，改编时会自动合并成集` });
    }

    const chapters: ParsedChapter[] = [];
    let splitCount = 0;
    for (const section of sections) {
        if (sourceChars(section.text) > EPISODE_SOURCE_CHARS) {
            const parts = chunkByParagraph(section.text, AUTO_SPLIT_WORDS);
            parts.forEach((text, index) => chapters.push({ title: `${section.title}（${index + 1}/${parts.length}）`, text, words: wordCount(text) }));
            splitCount++;
            continue;
        }
        chapters.push({ title: section.title, text: section.text, words: wordCount(section.text) });
    }
    if (splitCount) issues.push({ kind: "split_long", message: `${splitCount} 段长正文已自动拆分` });

    const empty = chapters.filter((chapter) => chapter.words === 0).length;
    if (empty) issues.push({ kind: "empty", message: `${empty} 个章节没有正文，已跳过` });
    const nonEmpty = chapters.filter((chapter) => chapter.words > 0);

    const seen = new Map<string, number>();
    for (const chapter of nonEmpty) seen.set(chapter.title, (seen.get(chapter.title) || 0) + 1);
    const duplicated = [...seen.values()].filter((count) => count > 1).length;
    if (duplicated) issues.push({ kind: "duplicate", message: `${duplicated} 个章节标题重复，可能是重复粘贴，请确认` });

    if (options.perEpisode) {
        return { chapters: nonEmpty, issues, sourceLength, words: nonEmpty.reduce((sum, chapter) => sum + chapter.words, 0), removedNoiseLines: cleaned.removed };
    }

    // 自动拆出的片段来自连续原文，避免短尾段合并时插入额外换行。
    const merged = !detectedHeading || splitCount ? { chapters: nonEmpty, count: 0 } : mergeShortChapters(nonEmpty);
    if (merged.count) issues.push({ kind: "short", message: `${merged.count} 个不足 ${SHORT_CHAPTER_WORDS} 字的短章（如序章、楔子）已并入相邻章节` });

    return { chapters: merged.chapters, issues, sourceLength, words: merged.chapters.reduce((sum, chapter) => sum + chapter.words, 0), removedNoiseLines: cleaned.removed };
}

/**
 * 序章、楔子、作者的话这类短章单独成章没有改编价值，还会让分集过碎：
 * 并入下一章开头（最后一章则并入上一章），标题保留为“序章 + 第一章”。
 */
function mergeShortChapters(chapters: ParsedChapter[]) {
    if (chapters.length < 2) return { chapters, count: 0 };
    const result: ParsedChapter[] = [];
    let carry: ParsedChapter | null = null;
    let count = 0;
    for (const chapter of chapters) {
        if (carry && sourceChars(`${carry.text}\n\n${chapter.text}`) > EPISODE_SOURCE_CHARS) {
            result.push(carry);
            carry = null;
        }
        if (carry) count++;
        const current: ParsedChapter = carry ? { title: `${carry.title} · ${chapter.title}`, text: `${carry.text}\n\n${chapter.text}`, words: carry.words + chapter.words } : chapter;
        carry = null;
        if (current.words < SHORT_CHAPTER_WORDS) {
            carry = current;
            continue;
        }
        result.push(current);
    }
    if (carry) {
        const last = result.at(-1);
        if (last && sourceChars(`${last.text}\n\n${carry.text}`) <= EPISODE_SOURCE_CHARS) {
            result[result.length - 1] = { title: last.title, text: `${last.text}\n\n${carry.text}`, words: last.words + carry.words };
            count++;
        } else {
            result.push(carry);
        }
    }
    return { chapters: result, count };
}

/** 从文件名推导作品名：去掉扩展名与常见的“全本/完结/TXT”后缀。 */
export function titleFromFileName(name: string) {
    return name
        .replace(/\.[^.]+$/, "")
        .replace(/[（(【[]?(?:全本|全集|完结|完本|精校|txt|TXT)[)）】\]]?/g, "")
        .replace(/[_\-\s]+$/g, "")
        .trim()
        .slice(0, 40);
}
