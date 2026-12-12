import { message } from "antd";
import { translate } from "@/i18n";

// Router links apply the basename automatically. Window navigation must include it too.
export function canvasEditorUrl(path: string, base = import.meta.env?.BASE_URL || "/") {
    if (!/^\/(?:teams\/[^/?#\\]+\/)?canvas(?:\/[^/?#\\]+)?(?:[?#]|$)/u.test(path)) throw new Error("Invalid canvas path");
    return base.replace(/\/+$/u, "") + path;
}

// Claim the tab during the click, before server-side saves can exhaust user activation.
export function reserveCanvasTab() {
    const tab = window.open("about:blank", "_blank");
    if (!tab) {
        message.error(translate("studio.canvasPopupBlocked"));
        return null;
    }
    tab.opener = null;
    const loading = translate("studio.openingCanvas");
    tab.document.title = loading;
    tab.document.body.textContent = loading;
    let committed = false;
    return {
        show(path: string) {
            if (committed || tab.closed) return;
            tab.location.replace(canvasEditorUrl(path));
            committed = true;
        },
        cancel() {
            if (!committed && !tab.closed) tab.close();
        },
    };
}

export function openCanvasTab(path: string) {
    const tab = reserveCanvasTab();
    if (!tab) return false;
    try {
        tab.show(path);
        return true;
    } finally {
        tab.cancel();
    }
}
