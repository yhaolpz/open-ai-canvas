import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { SlidersHorizontal } from "lucide-react";
import { Button, InputNumber, Radio, Switch } from "antd";
import { AppModal } from "@/components/ui/product/app-modal";
import { studioFlow, saveVideoDraft, videoDraft, type StudioVideoOptions } from "@/lib/studio-video";

type Props = { model: string; value?: string; onChange: (value: string) => void; canvas?: boolean };
export function StudioVideoSettings(props: Props) {
    const flow = studioFlow(props.model);
    if (!flow) return null;
    return <VideoDialog key={flow} {...props} flow={flow} />;
}
function VideoDialog({ flow, value, onChange, canvas }: Props & { flow: number }) {
    const { i18n } = useTranslation();
    const l = (zh: string, en: string) => (i18n.language.startsWith("en") ? en : zh);
    const title = l("生成设置", "Generation settings");
    const name = ["", l("二采", "Two-pass"), l("极速", "Fast"), l("一采", "Single-pass"), l("低显存", "Low VRAM")][flow];
    const [open, setOpen] = useState(false);
    const [d, set] = useState<StudioVideoOptions>({ flow });
    const patch = (v: Partial<StudioVideoOptions>) => set((old) => ({ ...old, ...v }));
    const steps = d.steps ?? (flow === 1 ? (d.style === "action" ? 12 : 10) : flow === 3 ? 20 : 12);
    const detailed = flow === 1 || flow === 3;
    const maxMp = flow >= 3 ? 1 : 16;
    const row = (label: string, control: ReactNode, tip?: string) => (
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-2">
            <div className="min-w-0">
                <div className="text-sm font-medium">{label}</div>
                {tip && <div className="mt-1 max-w-72 text-xs leading-5 text-foreground/55">{tip}</div>}
            </div>
            {control}
        </div>
    );
    const choice = (label: string, active: string, items: [string, string][], select: (s: string) => void, tip?: string) =>
        row(label, <Radio.Group aria-label={label} value={active} size="small" onChange={(e) => select(e.target.value)} optionType="button" buttonStyle="solid" options={items.map(([value, label]) => ({ value, label }))} />, tip);
    const toggle = (label: string, checked: boolean, change: (v: boolean) => void, tip?: string) => row(label, <Switch aria-label={label} checked={checked} onChange={change} />, tip);
    const number = (label: string, n: number, min: number, max: number, update: (n: number) => void, step = 1) =>
        row(
            label,
            <InputNumber
                aria-label={label}
                value={n}
                min={min}
                max={max}
                step={step}
                precision={step === 1 ? 0 : 2}
                onChange={(x) => {
                    if (x != null) update(Math.max(min, Math.min(x, max)));
                }}
            />,
        );
    const section = (caption: string, body: ReactNode) => (
        <section className="mt-4 border-t border-foreground/10 pt-4">
            <h3 className="mb-1 text-xs font-semibold text-foreground/55">{caption}</h3>
            {body}
        </section>
    );
    const hasFace = !!d.face && d.face !== "off";
    const changed = Object.keys(videoDraft(value, flow)).length > 1;
    return (
        <>
            <button
                type="button"
                title={title}
                aria-haspopup="dialog"
                aria-expanded={open}
                onClick={(e) => {
                    e.stopPropagation();
                    set(videoDraft(value, flow));
                    setOpen(true);
                }}
                className={canvas ? "canvas-node-composer-settings-trigger inline-flex shrink-0 items-center gap-1 whitespace-nowrap" : "creation-chat-control shrink-0"}
            >
                <SlidersHorizontal className="size-3.5" />
                <span>{title}</span>
                {changed && <span className="size-1.5 rounded-full bg-current" />}
            </button>
            <AppModal
                open={open}
                width={580}
                centered
                title={title + " · " + name}
                onCancel={() => setOpen(false)}
                footer={
                    <div className="flex items-center gap-2">
                        <Button type="text" onClick={() => set({ flow })}>
                            {l("恢复默认", "Reset")}
                        </Button>
                        <div className="flex-1" />
                        <Button onClick={() => setOpen(false)}>{l("取消", "Cancel")}</Button>
                        <Button
                            type="primary"
                            onClick={() => {
                                onChange(saveVideoDraft(value, d));
                                setOpen(false);
                            }}
                        >
                            {l("应用设置", "Apply")}
                        </Button>
                    </div>
                }
            >
                <div
                    className="thin-scrollbar max-h-[65vh] overflow-y-auto pr-2"
                    data-canvas-no-zoom="true"
                    data-canvas-wheel-scroll="true"
                    onPointerDown={(e) => e.stopPropagation()}
                    onClick={(e) => e.stopPropagation()}
                    onWheel={(e) => e.stopPropagation()}
                >
                    {choice(
                        l("提示词输入方式", "Prompt input"),
                        d.promptMode ?? "natural",
                        [
                            ["natural", l("自然语言转 H3", "Natural language to H3")],
                            ["h3", l("H3 原文", "H3 directly")],
                        ],
                        (v) => patch({ promptMode: v as StudioVideoOptions["promptMode"] }),
                        d.promptMode === "h3" ? l("直接使用输入的 H3 提示词。", "Use your H3 prompt as written.") : l("使用「提示词偏好」中的 H3 系统提示词。", "Uses the H3 instructions from Prompt preferences."),
                    )}
                    {flow === 2 ? (
                        <>
                            {choice(
                                l("极速模式", "Engine"),
                                d.engine ?? "auto",
                                [
                                    ["auto", l("自动", "Auto")],
                                    ["pi", "pi-H3"],
                                    ["pika", "Pika"],
                                ],
                                (v) => patch({ engine: v as StudioVideoOptions["engine"] }),
                                l("自动模式下单张图用 pi-H3，纯文本或多参考用 Pika。", "Auto uses pi-H3 for one frame and Pika for text or multiple references."),
                            )}
                            {d.engine !== "pika" &&
                                choice(
                                    l("pi-H3 步数", "pi-H3 steps"),
                                    String(d.piSteps ?? 2),
                                    [
                                        ["2", l("2 步", "2 steps")],
                                        ["4", l("4 步", "4 steps")],
                                    ],
                                    (v) => patch({ piSteps: Number(v) }),
                                    l("pi-H3 需要首帧，可再添加一张尾帧。", "Provide a first frame and an optional last frame."),
                                )}
                        </>
                    ) : (
                        choice(
                            l("图片用途", "Image input"),
                            d.frames ?? "reference",
                            [
                                ["reference", l("参考图", "References")],
                                ["guide", l("首尾帧", "Keyframes")],
                            ],
                            (v) => patch({ frames: v as StudioVideoOptions["frames"] }),
                            d.frames === "guide" ? l("第一张作为首帧，第二张作为尾帧。", "First image starts the clip, second image ends it.") : undefined,
                        )
                    )}
                    {flow !== 4 &&
                        choice(
                            l("镜头类型", "Shot type"),
                            d.style ?? "dialogue",
                            [
                                ["dialogue", l("文戏", "Dialogue")],
                                ["action", l("武戏", "Action")],
                            ],
                            (v) => patch({ style: v as StudioVideoOptions["style"], ...(flow === 1 ? { steps: v === "action" ? 12 : 10, transition: 6 } : {}) }),
                        )}
                    {flow !== 4 && d.style === "action" && number(l("动作速度", "Movement speed"), d.speed ?? 3, -10, 10, (v) => patch({ speed: v }), 0.1)}
                    {section(
                        l("采样与输出", "Sampling and output"),
                        <>
                            {flow !== 2 && number(l("总步数", "Total steps"), steps, 2, 100, (v) => patch({ steps: v, transition: Math.min(d.transition ?? 6, v - 1) }))}
                            {flow === 1 && (
                                <>
                                    {number(l("一采步数", "First-pass steps"), Math.min(d.transition ?? 6, steps - 1), 1, steps - 1, (v) => patch({ transition: v }))}
                                    {number(l("一采比例", "First-pass scale"), d.scale ?? 0.6, 0.25, 1, (v) => patch({ scale: v }), 0.05)}
                                    {toggle(l("高分辨率分块", "High-resolution tiling"), !!d.tiling, (v) => patch({ tiling: v }))}
                                </>
                            )}
                            {toggle(
                                l("自定义百万像素", "Custom megapixels"),
                                !!d.mp,
                                (v) => patch({ mp: v ? [0, 0.63, 0.63, 1, 0.2][flow] : undefined }),
                                d.mp ? l("将覆盖外面的清晰度选项，画幅保持不变。", "Overrides resolution, keeping the aspect ratio.") : l("跟随外面的画幅与清晰度。", "Uses the selected ratio and resolution."),
                            )}
                            {d.mp ? number(l("百万像素（MP）", "Megapixels (MP)"), d.mp, 0.1, maxMp, (v) => patch({ mp: v }), 0.01) : null}
                            {flow === 3 &&
                                choice(
                                    l("成片放大", "Upscaling"),
                                    d.upscale ?? "none",
                                    [
                                        ["none", l("不放大", "None")],
                                        ["relay", "RelayVSR 2×"],
                                        ["seed", "SeedVR2 2×"],
                                    ],
                                    (v) => patch({ upscale: v as StudioVideoOptions["upscale"] }),
                                )}
                            {toggle(l("固定种子", "Fixed seed"), d.seed !== undefined, (v) => patch({ seed: v ? 42 : undefined }))}
                            {d.seed !== undefined && number(l("种子", "Seed"), d.seed, 0, Number.MAX_SAFE_INTEGER, (v) => patch({ seed: v }))}
                        </>,
                    )}
                    {detailed &&
                        section(
                            l("人物与画面", "People and visuals"),
                            <>
                                {toggle(l("远处人脸崩坏修复", "Distant face repair"), hasFace, (v) => patch({ face: v ? "fast" : "off" }))}
                                {hasFace &&
                                    choice(
                                        l("修复方式", "Repair mode"),
                                        d.face ?? "fast",
                                        [
                                            ["fast", l("人脸细化", "Face refinement")],
                                            ["quality", l("人脸重绘", "Face inpainting")],
                                        ],
                                        (v) => patch({ face: v as StudioVideoOptions["face"] }),
                                        d.face === "quality" ? l("重绘较慢，五官和表情可能发生变化。", "Slower. Features and expressions may change.") : l("细化较快，尽量保留原表情和口型。", "Faster. Favors original expressions and lip movement."),
                                    )}
                                {toggle(l("近景人脸细节和表情优化", "Close-up face details and expressions"), d.realism ?? flow === 1, (v) => patch({ realism: v }))}
                                {toggle(l("高速动作模糊优化", "Fast motion refinement"), !!d.motion, (v) => patch({ motion: v }))}
                                {toggle(l("电影感", "Cinematic look"), !!d.cinematic, (v) => patch({ cinematic: v }))}
                                {toggle("Mystic V5", !!d.mystic, (v) => patch({ mystic: v }))}
                                {toggle(l("参考音频驱动口型", "Lip sync to reference audio"), !!d.drive, (v) => patch({ drive: v }), d.drive ? l("请添加一段参考音频。", "Attach a reference audio clip.") : undefined)}
                            </>,
                        )}
                </div>
            </AppModal>
        </>
    );
}
