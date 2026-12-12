import { statSync } from "node:fs";
import { resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig, mergeConfig, type Plugin } from "vite";
import projectConfig from "./vite.config";

const web = fileURLToPath(new URL(".", import.meta.url));
const publicDir = resolve(web, "public");
const prefix = "/proxy/13030/";
const assetFiles = new Map<string, boolean>();

function localPublicAsset(path: string) {
    if (path.startsWith("/inspiration-thumbs/") || path.startsWith("/inspirations/")) return true;
    const cached = assetFiles.get(path);
    if (cached !== undefined) return cached;
    const file = resolve(publicDir, path.slice(1));
    const found = file.startsWith(publicDir + sep) && Boolean(statSync(file, { throwIfNoEntry: false })?.isFile());
    assetFiles.set(path, found);
    return found;
}

const subpath: Plugin = {
    name: "ahab-studio-jupyter-prefix",
    enforce: "pre",
    configurePreviewServer(server) {
        server.middlewares.use((req, _res, next) => {
            if (req.url?.startsWith(prefix)) req.url = "/" + req.url.slice(prefix.length);
            next();
        });
    },
    transform(source, id) {
        if (!id.startsWith(web + "src/") && !id.startsWith("\0")) return;
        let code = source.replace(/(["'])(\/[A-Za-z0-9_.\/@-]+\.[A-Za-z0-9]{2,8})\1/g, (literal, quote, path: string) =>
            localPublicAsset(path) ? quote + prefix + path.slice(1) + quote : literal,
        );
        if (id === web + "src/router.tsx") {
            if (!/\]\);\s*$/.test(code)) throw new Error("Unexpected studio router declaration");
            code = code.replace(/\]\);\s*$/, "], { basename: import.meta.env.BASE_URL });\n");
        }
        if (code !== source) return { code, map: null };
    },
};

export default defineConfig(({ isPreview }) => mergeConfig(projectConfig, {
    base: isPreview ? "/" : prefix,
    plugins: [subpath],
    build: { outDir: "/opt/ahab-studio/frontend", emptyOutDir: true },
    preview: { host: "127.0.0.1", port: 13030, strictPort: true, allowedHosts: [process.env.AHAB_STUDIO_HOST || "localhost"] },
}));
