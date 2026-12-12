import type { ReferenceImage } from "@/types/image";
import { studioFlow, videoDraft } from "./studio-video";

type Role = NonNullable<ReferenceImage["role"]>;
const ends: [Role, string][] = [
    ["first_frame", "(?:首帧图?|起始帧|第一帧|开场画面|first frame|start frame)"],
    ["last_frame", "(?:尾帧图?|结束帧|最后一帧|结尾画面|last frame|end frame)"],
    ["reference", "(?:仅供参考|只参考|参考图|参考素材|reference)"],
];

// Match explicit assignments, not every mention of a person or a frame.
function describedRole(prompt: string, index: number): Role | undefined {
    const n = "[" + index + "一二三四五六七八九"[index - 1] + "]";
    const image = "(?:@?(?:图片?|照片|image|picture) *" + n + "(?![0-9])|第 *" + n + " *张(?:图片?|照片)?)";
    const link = " *[：:=]? *(?:用来|用作|设为|设置为|设成|作为|当作|做为|用做|是|为|做|当|用|作|as|is)? *(?:视频的?|the )? *";
    const normalized = prompt.replace(/\s+/g, " ");
    for (const [role, name] of ends) {
        const forward = image + link + name;
        const reverse = name + " *[：:=]? *(?:使用|选用|采用|选|用|为|是|设为|换成|设置为|is|uses?)? *" + image;
        for (const match of normalized.matchAll(new RegExp(forward + "|" + reverse, "gi"))) {
            if (!/(?:不|不要|别|禁止|不用|不要用|不要把|不要将|not) *$/i.test(normalized.slice(0, match.index))) return role;
        }
    }
}

// This is shared by the visible preview and submit. Stored choices belong to
// the attachment, while inferred roles are recalculated after reorder/edit.
export function studioPictures<T extends Pick<ReferenceImage, "role">>(images: T[], prompt: string, model: string, draft: string | undefined, otherMedia: boolean) {
    const flow = studioFlow(model);
    if (!flow || !images.length) return images;
    const { engine, promptMode } = videoDraft(draft, flow);
    const roles = images.map((item, i) => item.role || (promptMode !== "h3" ? describedRole(prompt, i + 1) : undefined));
    if (flow === 2 && !otherMedia && engine !== "pika") {
        if (engine === "pi" && images.length === 2) {
            if (!roles[0]) roles[0] = roles[1] === "first_frame" ? "last_frame" : "first_frame";
            if (!roles[1]) roles[1] = roles[0] === "first_frame" ? "last_frame" : "first_frame";
        } else if (images.length === 1 && !roles[0]) roles[0] = "first_frame";
    }
    return images.map((item, i) => ({ ...item, role: roles[i] || "reference" }));
}
