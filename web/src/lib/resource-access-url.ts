/** Resolve signed application resources under the studio mount, preserving the exact query. */
export function resolveAccessPath(url: string, apiBase: string) {
    if (!url || /^(?:[a-z][a-z\d+.\-]*:|\/\/)/i.test(url)) return url;
    const base = apiBase.trim().replace(/\/+$/, "");
    if (base.startsWith("/") && !base.startsWith("//") && url.startsWith("/api/")) {
        return base + url.slice("/api".length);
    }
    return /^https?:\/\//i.test(base) ? new URL(url, base + "/").toString() : url;
}

/** Signed paths behind the instance proxy still need its same-origin session. */
export function resourceFetchOptions(url: string, delivery: string): Pick<RequestInit, "credentials" | "cache"> {
	const platform = delivery === "platform-local" || delivery === "platform-proxy";
	if (platform && url.startsWith("/") && !url.startsWith("//")) {
		return { credentials: "same-origin", cache: "no-store" };
	}
	if (platform && !url.includes("/public/resources/")) return { credentials: "include", cache: "no-store" };
	return { credentials: "omit", cache: "default" };
}

/** A proxy login page can have HTTP status 200. It is never a media asset. */
export function usableResourceBlob(blob: Blob | null | undefined): blob is Blob {
	return !!blob && blob.size > 0 && !/^(?:text\/html|application\/xhtml\+xml)(?:;|$)/i.test(blob.type);
}
