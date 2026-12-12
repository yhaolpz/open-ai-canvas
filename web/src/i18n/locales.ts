/** 界面支持的语言。code 同时用作 i18next 语言、<html lang> 和 Intl 区域设置。 */
// label 是各语言的自称（看不懂当前语言也能找回来），short 用于顶栏按钮，english 作为副标题。
const LOCALE_CATALOG = [
    { code: "zh-CN", label: "简体中文", short: "中文", english: "Chinese (Simplified)" },
    { code: "en-US", label: "English", short: "EN", english: "English" },
    { code: "fr-FR", label: "Français", short: "FR", english: "French" },
    { code: "de-DE", label: "Deutsch", short: "DE", english: "German" },
    { code: "ja-JP", label: "日本語", short: "日本語", english: "Japanese" },
    { code: "ko-KR", label: "한국어", short: "한국어", english: "Korean" },
] as const;

export type AppLocale = (typeof LOCALE_CATALOG)[number]["code"];

export const SUPPORTED_LOCALES = LOCALE_CATALOG.filter(({ code }) => code === "zh-CN" || code === "en-US");

export const DEFAULT_LOCALE: AppLocale = "zh-CN";

export function isAppLocale(value: unknown): value is AppLocale {
    return SUPPORTED_LOCALES.some((locale) => locale.code === value);
}

/** 浏览器语言按主标签匹配到已开放的界面语言。 */
export function matchAppLocale(value: string | undefined | null): AppLocale | undefined {
    const normalized = (value || "").trim().toLowerCase();
    if (!normalized) return undefined;
    const exact = SUPPORTED_LOCALES.find((locale) => locale.code.toLowerCase() === normalized);
    if (exact) return exact.code;
    const primary = normalized.split(/[-_]/)[0];
    return SUPPORTED_LOCALES.find((locale) => locale.code.toLowerCase().split("-")[0] === primary)?.code;
}

/** 首次访问时按浏览器语言偏好选择界面语言，都不支持时回退简体中文。 */
export function detectBrowserLocale(languages: readonly string[] | undefined = typeof navigator === "undefined" ? undefined : navigator.languages): AppLocale {
    for (const language of languages || []) {
        const matched = matchAppLocale(language);
        if (matched) return matched;
    }
    return DEFAULT_LOCALE;
}
