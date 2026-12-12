import { test, expect } from "bun:test";
import { Window } from "happy-dom";
import { createElement } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { useSpeechRecognition } from "../src/hooks/use-speech-recognition";

test("live dictation revises interim text, commits once and drops cancelled results", async () => {
    const dom = new Window();
    const old = Object.getOwnPropertyDescriptor(globalThis, "window");
    Object.defineProperty(globalThis, "window", { value: dom, configurable: true });
    let current: Speech;
    class Speech {
        interimResults = false;
        onresult?: (event: unknown) => void;
        onend?: () => void;
        start() { current = this; }
        stop() { this.onend?.(); }
        abort() {}
    }
    Object.assign(dom, { SpeechRecognition: Speech });
    let api!: ReturnType<typeof useSpeechRecognition>;
    let preview = "";
    function Probe() {
        api = useSpeechRecognition({ onPreview: (text) => { preview = text; } });
        return null;
    }
    const root = createRoot(dom.document.createElement("div") as unknown as HTMLElement);
    function emit(words: string[], done: number) {
        current.onresult?.({ results: words.map((transcript, i) => ({ isFinal: i < done, 0: { transcript } })) });
    }
    try {
        flushSync(() => root.render(createElement(Probe)));
        flushSync(() => api.start());
        expect(current!.interimResults).toBe(true);
        emit(["请生"], 0);
        expect(preview).toBe("请生");
        emit(["请生成", "雨"], 1);
        expect(preview).toBe("请生成 雨");
        emit(["请生成", "雨天"], 2);
        expect(await api.stop()).toBe("请生成 雨天");
        api.start();
        emit(["草稿"], 0);
        const late = current!.onresult;
        api.cancel();
        late?.({ results: [{ isFinal: true, 0: { transcript: "超时" } }] });
        expect(preview).toBe("");
        expect(await api.stop()).toBe("");
    } finally {
        root.unmount();
        // React may still dispatch a scheduled callback against window after unmount.
        await new Promise<void>((resolve) => setImmediate(resolve));
        if (old) Object.defineProperty(globalThis, "window", old);
        else Reflect.deleteProperty(globalThis, "window");
        await dom.happyDOM.close();
    }
});
