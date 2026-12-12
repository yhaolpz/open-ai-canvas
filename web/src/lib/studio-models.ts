export const studioGroups = ["video", "text", "image", "audio", "enhancement", "other"] as const;
type Group = (typeof studioGroups)[number];
type Model = { name: string; files: string[] };

function classify(file: string, folder: string): [Group, string] {
    const stem = (file.split(/[\\/]/).pop() || file).replace(/\.(gguf|safetensors|ckpt|bin|pt)$/i, "");
    if (folder === "LLM") return ["text", stem.replace(/-Q\d.*$/i, "")];
    if (/^minimax_h3_/i.test(stem)) return ["video", "MiniMax H3"];
    if (/^qwen_image_2\.1_/i.test(stem)) return ["image", /_turbo_/i.test(stem) ? "Qwen Image 2.1 Turbo" : "Qwen Image 2.1"];
    if (/^minimax_music3_/i.test(stem)) return ["audio", "MiniMax Music 3"];
    if (/^relayvsr_/i.test(stem)) return ["enhancement", "RelayVSR"];
    if (/^seedvr2_/i.test(stem)) return ["enhancement", "SeedVR2"];
    return ["other", stem];
}

export function studioInventory(entries: Record<string, string[]>) {
    const groups = new Map<Group, Model[]>(studioGroups.map((key) => [key, []]));
    const auxiliary: Record<string, string[]> = {};
    for (const [folder, files] of Object.entries(entries)) {
        if (folder === "workflows") continue;
        for (const file of new Set(files)) {
            if (!["diffusion_models", "checkpoints", "LLM"].includes(folder) || /mmproj/i.test(file)) {
                (auxiliary[/mmproj/i.test(file) ? "mmproj" : folder] ??= []).push(file);
                continue;
            }
            const [key, name] = classify(file, folder);
            const list = groups.get(key)!;
            const model = list.find((entry) => entry.name === name);
            if (model) model.files.push(file);
            else list.push({ name, files: [file] });
        }
    }
    const workflows = (entries.workflows ?? []).filter((file) => /\.json$/i.test(file)).map((file) => file.replace(/(\.app)?\.json$/i, ""));
    return { groups, auxiliary, workflows };
}
