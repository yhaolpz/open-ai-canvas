import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import type { Plugin } from "vite";

export function builtinSkillEntries(webDir: string): Plugin {
    const moduleId = "virtual:builtin-skill-entries";
    const resolvedId = "\0" + moduleId;
    const packagesDir = resolve(webDir, "../backend/builtin/curated/packages");
    return {
        name: "builtin-skill-entries",
        resolveId(id) {
            return id === moduleId ? resolvedId : undefined;
        },
        load(id) {
            if (id !== resolvedId) return;
            const entries = readdirSync(packagesDir, { withFileTypes: true })
                .filter((entry) => entry.isDirectory())
                .map((entry) => {
                    const file = resolve(packagesDir, entry.name, "SKILL.md");
                    this.addWatchFile(file);
                    const markdown = readFileSync(file, "utf8");
                    return [entry.name, markdown.replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, "").trim()];
                });
            return `export default ${JSON.stringify(Object.fromEntries(entries))};`;
        },
    };
}
