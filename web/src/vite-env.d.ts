/// <reference types="vite/client" />

declare module "virtual:builtin-skill-entries" {
    const entries: Readonly<Record<string, string>>;
    export const localSkills: ReadonlyArray<{ key: string; name: string; description: string; category: string }>;
    export default entries;
}

declare const __APP_VERSION__: string;
declare const __APP_CONTRIBUTORS_MARKDOWN__: string;

interface ImportMetaEnv {
    readonly VITE_AUDIO_STEM_MODEL_BASE_URL?: string;
    readonly VITE_APP_VERSION?: string;
    readonly VITE_BUILD_COMMIT?: string;
    readonly VITE_BUILD_TIME?: string;
}
