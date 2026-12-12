import { expect, test } from "bun:test";
import { resolveAccessPath, resourceFetchOptions, usableResourceBlob } from "../src/lib/resource-access-url";

const mount = "/proxy/13030/api";
const path = "/api/public/resources/example/file?expires=123&signature=a%2Bb%3D&variant=original";

test("signed preview and download stay under the studio proxy", () => {
    const served = "/proxy/13030" + path;
    expect(resolveAccessPath(path, mount + "/")).toBe(served);
    expect(resolveAccessPath(served, mount)).toBe(served);
    expect(resolveAccessPath("/api/resources/example/file", mount)).toBe(mount + "/resources/example/file");
});

test("preserves direct API, absolute, CDN and local media addresses", () => {
    expect(resolveAccessPath(path, "/api")).toBe(path);
    expect(resolveAccessPath(path, "https://studio.example/api")).toBe("https://studio.example" + path);
    for (const url of ["https://cdn.example/video.mp4", "//cdn.example/image", "data:image/png;base64,AA", "blob:example", "/static/logo.png"]) {
        expect(resolveAccessPath(url, mount)).toBe(url);
    }
});

test("mounted resource downloads keep the local proxy session without sending it to remote signed URLs", () => {
	const mounted = resolveAccessPath(path, mount);
	expect(resourceFetchOptions(mounted, "platform-local")).toEqual({ credentials: "same-origin", cache: "no-store" });
	expect(resourceFetchOptions(mounted, "platform-proxy").credentials).toBe("same-origin");
	expect(resourceFetchOptions("https://media.example" + path, "platform-local").credentials).toBe("omit");
	expect(resourceFetchOptions("//media.example" + path, "platform-proxy").credentials).toBe("omit");
	expect(resourceFetchOptions("https://cdn.example/upload.mp4", "cdn").credentials).toBe("omit");
});

test("empty replies and cached login pages cannot be used as media", () => {
	expect(usableResourceBlob(new Blob([]))).toBe(false);
	expect(usableResourceBlob(new Blob(["login"], { type: "text/html; charset=utf-8" }))).toBe(false);
	expect(usableResourceBlob(new Blob(["mp4"], { type: "video/mp4" }))).toBe(true);
	expect(usableResourceBlob(new Blob(["raw"], { type: "application/octet-stream" }))).toBe(true);
});
