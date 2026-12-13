import { describe, expect, test } from "bun:test";
import { analyzeNovel, EPISODE_SOURCE_CHARS, sourceChars } from "../src/lib/drama/novel-parse";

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

    test("script and fixed chapters retain the entire episode and flag its length", () => {
        const text = "甲：“求订阅。”\n" + "甲：“请保留这句话。”\n".repeat(6100).trim();
        const result = analyzeNovel("第一集 对白\n" + text, { perEpisode: true });
        expect(result.chapters.length).toBe(1);
        expect(result.chapters[0].text).toBe(text);
        expect(result.issues.map(({ kind }) => kind)).toEqual(["too_long"]);
    });

    test("a short preface or ending cannot push a full chapter over the production limit", () => {
        const raw = "前言\n开场\n第一章 群山\n" + "山".repeat(EPISODE_SOURCE_CHARS) + "\n第二章 结束\n终点";
        const result = analyzeNovel(raw);
        expect(result.chapters.map(({ words }) => words)).toEqual([2, EPISODE_SOURCE_CHARS, 2]);
    });
});
