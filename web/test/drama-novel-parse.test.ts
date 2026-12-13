import { describe, expect, test } from "bun:test";
import { analyzeNovel, detectDramaSource, EPISODE_SOURCE_CHARS, sourceChars } from "../src/lib/drama/novel-parse";

describe("long drama source text", () => {
    test("automatic grouping prefers paragraphs, then complete sentences including closing quotes", () => {
        const paragraph = "甲".repeat(1800);
        const sentence = "“" + "乙".repeat(2400) + "。”";
        const raw = paragraph + "\n" + sentence.repeat(3);
        const { chapters } = analyzeNovel(raw);
        expect(chapters.map(({ text }) => text.trim())).toEqual([paragraph, sentence, sentence, sentence]);
    });

    test("one unbroken chapter is split by code point without dropping or duplicating text", () => {
        const raw = "一" + "𠮷🌙".repeat(9000);
        const { chapters } = analyzeNovel("第一章 夜行\n" + raw);
        expect(chapters.length).toBeGreaterThan(1);
        expect(chapters.every(({ text }) => sourceChars(text) <= EPISODE_SOURCE_CHARS && !/[\uD800-\uDFFF]/u.test(text))).toBe(true);
        expect(chapters.map(({ text }) => text).join("")).toBe(raw);
    });

    test("splitting accounts for spaces and never merges a short chapter beyond the source limit", () => {
        const raw = "月 ".repeat(9000) + "亮";
        const { chapters } = analyzeNovel("第一章 夜行\n" + raw + "\n第二章 天明\n" + "风".repeat(EPISODE_SOURCE_CHARS) + "\n第三章 结局\n尾声已至");
        expect(chapters.every(({ text }) => sourceChars(text) <= EPISODE_SOURCE_CHARS)).toBe(true);
        expect(
            chapters
                .map(({ text }) => text)
                .join("")
                .replace(/\s/g, ""),
        ).toBe(raw.replace(/\s/g, "") + "风".repeat(EPISODE_SOURCE_CHARS) + "尾声已至");
    });

    test("script and fixed chapters split without dropping dialogue", () => {
        const text = "甲：“求订阅。”\n" + "甲：“请保留这句话。”\n".repeat(6100).trim();
        const result = analyzeNovel("第一集 对白\n" + text, { perEpisode: true });
        expect(result.chapters.length).toBeGreaterThan(1);
        expect(result.chapters.map((chapter) => chapter.text).join("")).toBe(text);
        expect(result.issues.map(({ kind }) => kind)).toEqual(["split_long"]);
    });

    test("detects script headings and dialogue without treating a novel as a screenplay", () => {
        expect(detectDramaSource("## 第 ２ 集 归家\n台词")).toBe("script");
        expect(detectDramaSource("甲：走吗？\n乙（转身）：不了。")).toBe("script");
        expect(detectDramaSource("第一章 归家\n甲：走吗？\n乙：不了。")).toBe("novel");
        expect(detectDramaSource("雨停了，他推开门。")).toBe("novel");
    });

    test("counting includes a line break at the split, and many tiny episodes keep all headings", () => {
        const text = "甲".repeat(8999) + "\n" + "乙".repeat(91001);
        expect(analyzeNovel(text, { perEpisode: true }).sourceLength).toBe(100001);
        const raw = Array.from({ length: 3001 }, (_, i) => "第" + (i + 1) + "集\n走。").join("\n");
        const parts = analyzeNovel(raw, { perEpisode: true }).chapters;
        expect(parts.length).toBeLessThan(3000);
        expect(parts.map((part) => part.text).join("")).toBe(raw);
    });

    test("a short preface or ending cannot push a full chapter over the production limit", () => {
        const raw = "前言\n开场\n第一章 群山\n" + "山".repeat(EPISODE_SOURCE_CHARS) + "\n第二章 结束\n终点";
        const result = analyzeNovel(raw);
        expect(result.chapters.map(({ words }) => words)).toEqual([2, EPISODE_SOURCE_CHARS, 2]);
    });
});
