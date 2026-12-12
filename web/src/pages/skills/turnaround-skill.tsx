import { resolveResourceAccessURL } from "@/services/api/resources";
import { App, Button, Input, Modal, Segmented } from "antd";
import { Grid2X2, Plus, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { modelOptionName, resolveModelChannel, selectableModelsByCapability, useEffectiveConfig } from "@/stores/use-config-store";
import { runBackendGenerationTask } from "@/services/api/generation-task";
import type { ReferenceImage } from "@/types/image";
import { skillAccent, skillCategoryLabel } from "./skill-catalog";

const layoutPrompt = "制作一张 9:16 竖版、两行等高、两列等宽的 2×2 角色设定图。分界线严格居中，不留边框或格间空隙。上排只供人脸身份参考。下排只供服装和体型参考。四格采用同一人物的发型、服装、鞋、配饰、身材比例和配色，统一纯灰色无纹理背景与柔和棚拍光。\n\n上排为胸部以上肖像。两格清楚展示双肩、衣领和上胸，完整保留头顶、头发外轮廓与发饰，头顶和发饰上方留出自然的背景空间。额头到下巴的面部区域约占每格高度的 45–55%。两格取景尺度一致，五官和轮廓都清晰、完整。\n左上：正脸肖像。人物正视镜头，保留完整头发与发饰，双眼、眉毛、鼻唇和面部纹理清楚，肩部和上胸入画。\n右上：朝画面左侧的 90° 侧脸肖像。与左上同尺度，眼睛和下巴基本等高，完整展示额头、鼻尖、嘴唇、下巴和下颌轮廓。从鼻尖到画格左边缘保留约格宽 8–12% 的背景空间，肩部和上胸入画。\n左下：正面全身服装图，身体正对镜头，从发顶到鞋底完整入画。保留头型、发型和颈部。把正脸区域做成平整、均匀、哑光的肤色空白，只保留脸部外轮廓，脸内不出现眼睛、眉毛、鼻子、嘴唇或眼镜。空白只覆盖脸部，不遮挡头发、颈部和服装。\n右下：180° 正背面全身服装图，背完全朝向镜头，后脑、后背和鞋跟清楚，头与身体一起正对后方，不回头、不露侧脸。完整呈现背面发型和服装背部。\n\n下排只出现正面、背面两个方向，不出现全身侧面或三分之四角度。人物站姿自然一致，双手和鞋完整可见，发顶和鞋底尽量对齐，人物占各自格高约 90–94%。上排脸部身份清晰，下排脸部都没有可参考的五官。成图干净，无标题、文字、水印、字幕和播放控件。";
const sizes = { "1K": "576x1024", "1.5K": "864x1536", "2K": "1152x2048" };

function readImage(file: File): Promise<ReferenceImage> {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve({ id: crypto.randomUUID(), name: file.name, type: file.type, bytes: file.size, dataUrl: String(reader.result) });
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(file);
    });
}

export function TurnaroundSkill() {
    const { i18n } = useTranslation();
    const zh = i18n.language.startsWith("zh");
    const title = zh ? "角色四视图" : "Character sheet";
    const { message } = App.useApp();
    const config = useEffectiveConfig();
    const [open, setOpen] = useState(false);
    const [description, setDescription] = useState("");
    const [layout, setLayout] = useState(layoutPrompt);
    const [images, setImages] = useState<ReferenceImage[]>([]);
    const [busy, setBusy] = useState(false);
    const [turbo, setTurbo] = useState(false);
    const [size, setSize] = useState<keyof typeof sizes>("1K");
    const [result, setResult] = useState("");
    const key = "ahab-image-" + ((images.length ? 3 : 1) + Number(turbo));
    const workflow = selectableModelsByCapability(config, "image").find(value =>
        resolveModelChannel(config, value).id === "ahab-comfy" && modelOptionName(value) === key);
    const execute = async () => {
        if (busy || !workflow) return;
        setBusy(true);
        try {
            const subject = images.length ? "以输入的角色定妆图为人物身份参考，保留同一人物的五官、年龄感和体型。" : "按角色描述设计一个人物，四格使用同一人物身份。";
            const output = await runBackendGenerationTask({
                mode: "image", config: { ...config, model: workflow, imageModel: workflow, size: "9:16", imageResolution: size.toLowerCase(), imageParameters: undefined, count: "1" },
                prompt: [subject, description.trim(), layout.trim()].filter(Boolean).join("\n\n"),
                referenceImages: images, metadata: { source: "turnaround-skill" },
            });
            const url = output.images?.[0]?.dataUrl;
            if (!url) throw new Error(zh ? "未收到四视图" : "No sheet was returned");
            setResult(resolveResourceAccessURL(url));
        } catch (e) { message.error(String(e)); }
        finally { setBusy(false); }
    };
    return <>
        <button type="button" className="skill-tile text-left" data-accent={skillAccent("drama")} onClick={() => setOpen(true)}>
            <div className="skill-tile-head">
                <span className="skill-tile-glyph"><Grid2X2 size={19}/></span>
                <div className="skill-tile-heading"><h3 className="skill-tile-name">{title}</h3>
                    <span className="skill-tile-chip">{skillCategoryLabel("drama")}</span></div>
            </div>
            <p className="skill-tile-description">{zh ? "用角色描述或参考图生成正脸、侧脸、正面全身和背面全身的四格设定图。" : "Create front and profile portraits plus full-body front and rear views from text or images."}</p>
        </button>
        <Modal title={title} open={open} onCancel={() => setOpen(false)} footer={null} width={620}>
            <div className="flex flex-col gap-4 pt-2">
                <Input.TextArea rows={3} value={description} onChange={e => setDescription(e.target.value)}
                    placeholder={zh ? "描述角色外貌、服饰和风格，或添加参考图" : "Describe the character or add references"} />
                <div className="flex flex-wrap gap-2">
                    {images.map(img => <button key={img.id} type="button" className="relative size-20 overflow-hidden rounded-lg" aria-label={zh ? "移除" : "Remove"} onClick={() => setImages(images.filter(x => x.id !== img.id))}>
                        <img src={img.dataUrl} alt={img.name} className="size-full object-cover" /><X className="absolute right-1 top-1 size-5 rounded bg-black/60 text-white" />
                    </button>)}
                    {images.length < 4 && <label className="flex h-20 cursor-pointer items-center gap-1 rounded-lg border border-dashed border-foreground/25 px-3 text-xs">
                        <Plus size={16}/>{zh ? "参考图" : "Reference"} {images.length}/4
                        <input type="file" hidden multiple accept="image/png,image/jpeg,image/webp" onChange={async e => {
                            const files = Array.from(e.target.files ?? []); e.target.value = "";
                            if (files.length + images.length > 4) return void message.warning(zh ? "最多 4 张参考图" : "Up to four images");
                            try { setImages([...images, ...await Promise.all(files.map(readImage))]); } catch (error) { message.error(String(error)); }
                        }}/>
                    </label>}
                </div>
                <div className="flex flex-wrap justify-between gap-2">
                    <Segmented options={["Qwen Image 2.1", "Turbo"]} onChange={v => setTurbo(v === "Turbo")} />
                    <Segmented options={Object.keys(sizes)} value={size} onChange={v => setSize(v as keyof typeof sizes)} />
                </div>
                <details><summary className="cursor-pointer text-sm">{zh ? "四视图布局提示词" : "Layout prompt"}</summary>
                    <Input.TextArea className="mt-2" rows={5} value={layout} onChange={e => setLayout(e.target.value)}/>
                    <Button type="link" onClick={() => setLayout(layoutPrompt)}>{zh ? "恢复默认" : "Reset"}</Button></details>
                {!workflow && <p role="alert">{zh ? "请在系统渠道检查本机 Qwen Image 工作流" : "Check Qwen Image in System channels"}</p>}
                <Button type="primary" loading={busy} disabled={!workflow || (!images.length && !description.trim()) || !layout.trim()} onClick={() => void execute()}>{zh ? "生成四视图" : "Generate sheet"}</Button>
                {result && <a href={result} download="Ahab-character.png"><img alt={title} className="mx-auto max-h-96" src={result}/>{zh ? "下载四视图" : "Download"}</a>}
            </div>
        </Modal>
    </>;
}
