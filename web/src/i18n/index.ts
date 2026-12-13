import i18next, { type Resource } from "i18next";
import { initReactI18next } from "react-i18next";

import { useLocaleStore } from "@/stores/use-locale-store";
import { AREA_CATALOGS } from "./areas";
import { DEFAULT_LOCALE, SUPPORTED_LOCALES, type AppLocale } from "./locales";
import { deDE } from "./messages/de-DE";
import { enUS } from "./messages/en-US";
import { frFR } from "./messages/fr-FR";
import { jaJP } from "./messages/ja-JP";
import { koKR } from "./messages/ko-KR";
import { zhCN } from "./messages/zh-CN";
import { personalAppearanceMessages } from "./personal-appearance-messages";
import { personalAvatarMessages } from "./personal-avatar-messages";
import { membershipMessages } from "./membership-messages";

const CORE_CATALOGS: Record<AppLocale, object> = { "zh-CN": zhCN, "en-US": enUS, "fr-FR": frFR, "de-DE": deDE, "ja-JP": jaJP, "ko-KR": koKR };
const STUDIO_MESSAGES = {
    "zh-CN": {
        personalSettings: "个人设置",
        ownerProfile: "此创作台由当前实例共用，可在此更换头像。",
        personalSettingsSignIn: "未能连接创作台服务，请刷新页面重试。",
        comfyUIEndpoint: "镜像内 ComfyUI 接口",
        systemModelSettings: "系统模型配置",
        endpointNotConfigured: "未配置接口地址",
        endpointAddress: "接口地址",
        channels: {
            title: "内置渠道",
            workflowLabel: "内置渠道 · 工作流",
            refresh: "刷新目录",
            flowCount: "{{count}} 条工作流",
            workflows: "镜像工作流",
            video: "视频模型",
            text: "文本模型",
            image: "生图模型",
            audio: "音频模型",
            enhancement: "放大模型",
            other: "其他模型",
            hint: "在模型选择中设置默认工作流。下方模型文件仅供核对。",
            unavailable: "未能读取 {{names}}",
            loading: "正在读取模型目录…",
            empty: "暂未检测到对应模型",
            error: "模型目录读取失败，请刷新重试。",
        },
        returnToStudio: "返回创作台",
        back: "返回",
        releaseNotes: "## Ahab 创作台\n\n- 画布编辑器在新标签页中打开，保留原来的创作页面。\n- 制作助手支持拆分镜头、编辑画布节点和调用镜像工作流。",
        assistant: "制作助手",
        openingCanvas: "正在打开画布…",
        canvasPopupBlocked: "请允许此网站打开新标签页，再试一次。",
        discussWithAssistant: "与制作助手讨论",
        discussShot: "与制作助手讨论镜头 {{number}}",
        openAssistant: "打开{{name}}",
        assistantHint: "可拖动，聚焦后可用方向键移动",
        closeAssistant: "收起助手",
        awaitingApproval: "等待审批",
        newChat: "新对话",
        selectChat: "切换历史对话",
        modes: { video: "视频", image: "图片", text: "文本", group: "创作模式" },
    },
    "en-US": {
        personalSettings: "Personal settings",
        ownerProfile: "This instance shares one workspace. You can change its avatar here.",
        personalSettingsSignIn: "Could not reach the studio. Refresh to retry.",
        comfyUIEndpoint: "ComfyUI endpoint in this image",
        systemModelSettings: "System model settings",
        endpointNotConfigured: "Endpoint URL is unconfigured",
        endpointAddress: "Endpoint URL",
        channels: {
            title: "Built-in channels",
            workflowLabel: "Built-in channel · Workflow",
            refresh: "Refresh catalog",
            flowCount: "{{count}} workflows",
            workflows: "Workflows",
            video: "Video models",
            text: "Language models",
            image: "Image models",
            audio: "Audio models",
            enhancement: "Upscalers",
            other: "Other models",
            hint: "Pick default workflows in Model selection. Model files are listed below for reference.",
            unavailable: "Unable to read {{names}}",
            loading: "Reading models…",
            empty: "No matching models found",
            error: "Could not read the catalog. Refresh to try again.",
        },
        returnToStudio: "Back to Studio",
        back: "Back",
        releaseNotes: "## Ahab Studio\n\n- The canvas editor opens in a new tab so your original page stays open.\n- The production assistant can plan shots, edit canvas nodes and run local workflows.",
        assistant: "Production assistant",
        openingCanvas: "Opening canvas…",
        canvasPopupBlocked: "Allow this site to open a new tab and try again.",
        discussWithAssistant: "Discuss with the production assistant",
        discussShot: "Discuss shot {{number}} with the production assistant",
        openAssistant: "Open {{name}}",
        assistantHint: "Drag to move, or use the arrow keys while focused",
        closeAssistant: "Close assistant",
        awaitingApproval: "Awaiting approval",
        newChat: "New chat",
        selectChat: "Switch conversations",
        modes: { video: "Video", image: "Image", text: "Text", group: "Creation mode" },
    },
};

/** 每种语言 = 公共目录 + 各页面区域目录（区域名作为顶级命名空间）。 */
function buildResources(): Resource {
    return Object.fromEntries(
        SUPPORTED_LOCALES.map(({ code }) => [
            code,
            {
                translation: {
                    ...CORE_CATALOGS[code],
                    studio: STUDIO_MESSAGES[code === "en-US" ? "en-US" : "zh-CN"],
                    personalAppearance: personalAppearanceMessages[code],
                    personalAvatar: personalAvatarMessages[code],
                    membership: membershipMessages[code],
                    ...Object.fromEntries(Object.entries(AREA_CATALOGS).map(([area, catalog]) => [area, catalog[code]])),
                },
            },
        ]),
    );
}

/**
 * 应用唯一的 i18next 实例。语言来自 useLocaleStore（本设备偏好，首次按浏览器语言），
 * 缺失的键回退到简体中文，保证未翻译的页面仍可用。资源随包内联，初始化同步完成。
 */
export const i18n = i18next.createInstance();

void i18n.use(initReactI18next).init({
    resources: buildResources(),
    lng: useLocaleStore.getState().locale,
    fallbackLng: DEFAULT_LOCALE,
    initAsync: false,
    returnNull: false,
    interpolation: { escapeValue: false },
});

useLocaleStore.subscribe((state, previous) => {
    if (state.locale !== previous.locale) void i18n.changeLanguage(state.locale);
});

/** 当前界面语言；用于 Intl 日期与数字格式化。 */
export function currentLocale(): AppLocale {
    return useLocaleStore.getState().locale;
}

/** 非组件代码（服务层、工具函数）使用的翻译函数。 */
export function translate(key: string, options?: Record<string, unknown>): string {
    return i18n.t(key, options) as string;
}

/**
 * 用户切换界面语言：保存偏好后整页刷新。部分文案在模块加载或缓存数据里生成，
 * 只靠组件重渲染会出现新旧语言混排；刷新保证整页使用同一种语言。
 */
export function switchLocale(next: AppLocale) {
    if (next === currentLocale()) return;
    useLocaleStore.getState().setLocale(next);
    if (typeof window !== "undefined") window.location.reload();
}
