import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import type { Plugin } from "vite";
import { splitSkillFrontmatter } from "../src/pages/skills/skill-frontmatter";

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
            // The offline gallery uses the same instruction and metadata as the installed skill.
            const localSkills = ["ahab-character-four-view"].map((key) => {
                const file = resolve(webDir, "../backend/builtin", key, "SKILL.md");
                this.addWatchFile(file);
                const { frontmatter, body } = splitSkillFrontmatter(readFileSync(file, "utf8"));
                const { name, description } = Object.fromEntries((frontmatter?.entries ?? []).map(({ key, value }) => [key, value]));
                if (!name || !description || !body.trim()) throw new Error(`Invalid built-in skill: ${key}`);
                entries.push([key, body.trim()]);
                return { key, name, description, category: "drama" };
            });
            return `export const localSkills = ${JSON.stringify(localSkills)}; export default ${JSON.stringify(Object.fromEntries(entries))};`;
        },
    };
}
