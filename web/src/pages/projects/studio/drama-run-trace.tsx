import { Activity, ArrowRight, Check, ChevronDown, CircleAlert, Clock3, Loader2 } from "lucide-react";
import { useState } from "react";

import { progressFillStyle } from "@/lib/progress-fill";
import type { DramaSummary } from "@/services/api/drama";

type Props = {
    summary: DramaSummary;
    actionLabel?: string;
    actionBusy: boolean;
    onContinue: () => void;
    onStep: (key: string) => void;
};

function assetStatus({ castCount, castImagesReady, castImagesPending, inboxRetryCounts, production }: DramaSummary) {
    if (inboxRetryCounts.images) return { state: "blocked", badge: `${inboxRetryCounts.images} 张失败` };
    if (castImagesPending) return { state: "active", badge: `${castImagesPending} 张生成中` };
    if (!castCount) return { state: "todo", badge: "待建档" };
    if (castImagesReady === castCount) return { state: "done", badge: "已就绪" };
    const manual = production.settings.mediaMode === "manual" && !production.assetsReleased;
    return { state: "todo", badge: manual ? "手动生成" : "自动生成" };
}

export function DramaRunTrace({ summary, actionLabel, actionBusy, onContinue, onStep }: Props) {
    const [expanded, setExpanded] = useState(true);
    const { workflow, castCount, castImagesReady } = summary;
    // 共享资产按项目统计，只插入展示列表，不改变各集的四项进度。
    const steps = workflow.steps.map(({ key, label, state, detail, done, total }) => ({
        key,
        label,
        state,
        title: detail,
        detail: state === "blocked" ? `${done}/${total} 集` : detail,
        badge: state === "blocked" ? "查看问题" : state === "active" ? "当前" : "",
    }));
    const assets = { key: "assets", label: "共享资产", title: "打开项目共享资产", detail: `文字设定 ${castCount} 项`, ...assetStatus(summary) };
    steps.splice(1, 0, assets);
    const current = steps.find((step) => step.state === "blocked") ?? steps.find((step) => step.state === "active" && step !== assets);
    const { action } = workflow.primaryAction;
    const processing = action === "wait" && workflow.runningJobs > 0;
    const StatusIcon = workflow.phase === "blocked" ? CircleAlert : action === "complete" ? Check : processing ? Activity : Clock3;
    return (
        <section className={`drama-run-trace ${expanded ? "is-expanded" : ""}`} data-action={action} aria-label="制作轨迹">
            <div className="drama-run-trace-bar">
                <button type="button" className="drama-run-trace-trigger" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
                    <span className="drama-run-trace-mark" aria-hidden>
                        <StatusIcon className="size-5" />
                    </span>
                    <span className="drama-run-trace-copy">
                        <span className="drama-run-trace-overline">制作轨迹</span>
                        <strong>
                            {workflow.phaseLabel}
                            {current && ` · ${current.label}`}
                        </strong>
                    </span>
                    <span className="drama-run-trace-progress" aria-hidden>
                        总进度
                        <strong>
                            {workflow.progress}
                            <small>%</small>
                        </strong>
                    </span>
                    <ChevronDown className="drama-run-trace-chevron size-4" aria-hidden />
                </button>
                {actionLabel && (
                    <button type="button" className="drama-run-trace-primary" disabled={actionBusy} aria-busy={actionBusy} onClick={onContinue}>
                        {actionLabel}
                        {actionBusy ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" /> : <ArrowRight className="size-3.5" />}
                    </button>
                )}
            </div>
            <div className="drama-overview-progress-track drama-run-trace-meter" role="progressbar" aria-label="制作总进度" aria-valuemin={0} aria-valuemax={100} aria-valuenow={workflow.progress}>
                <span style={progressFillStyle(workflow.progress)} />
            </div>
            {expanded && (
                <div className="drama-run-trace-panel">
                    <div className="drama-run-trace-plan" aria-label="各工序进度">
                        {steps.map((step, index) => (
                            <button
                                key={step.key}
                                type="button"
                                className={`drama-run-trace-step is-${step.state}${step === assets ? " is-assets" : ""}`}
                                aria-current={step === current ? "step" : undefined}
                                title={step.title}
                                disabled={step !== assets && !workflow.totalEpisodes && step.state !== "blocked"}
                                onClick={() => onStep(step.key)}
                            >
                                <span className="drama-run-trace-step-rail">
                                    <span className="drama-run-trace-step-index" aria-hidden>
                                        {step.state === "done" ? (
                                            <Check className="size-3.5" />
                                        ) : step.state === "blocked" ? (
                                            <CircleAlert className="size-3.5" />
                                        ) : step.state === "active" && (step === assets || processing) ? (
                                            <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" />
                                        ) : (
                                            index + 1
                                        )}
                                    </span>
                                    {step.badge && <span className="drama-run-trace-step-state">{step.badge}</span>}
                                </span>
                                <span className="drama-run-trace-step-copy">
                                    <strong>{step.label}</strong>
                                    <small>{step.detail}</small>
                                    {step === assets && (
                                        <small>
                                            参考图 {castImagesReady ?? (castCount ? "—" : 0)}/{castCount} 就绪
                                        </small>
                                    )}
                                </span>
                            </button>
                        ))}
                    </div>
                    <div className="drama-run-trace-summary">
                        <div className="drama-run-trace-summary-copy">
                            <span>{actionLabel ? "下一步" : "制作状态"}</span>
                            <strong>{workflow.primaryAction.reason}</strong>
                            <p>提示词按文字设定撰写，可与参考图同时生成。参考图用于生成视频。</p>
                        </div>
                        <div className="drama-run-trace-stats">
                            <span>
                                运行中 <b>{workflow.runningJobs}</b>
                            </span>
                            <span>
                                排队 <b>{workflow.queuedJobs}</b>
                            </span>
                        </div>
                    </div>
                </div>
            )}
        </section>
    );
}
