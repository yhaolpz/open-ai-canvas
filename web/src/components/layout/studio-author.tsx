import { useTranslation } from "react-i18next";
import { Popover } from "antd";
import { ArrowUpRight, Info } from "lucide-react";

const douyinUrl = "https://www.douyin.com/user/MS4wLjABAAAApi3ohs8bSI4ythXAd2-OuD8fAqb99vjDrp8rO5FQrz3SG9wvRKYnMCoEARVDOO50";
const guideUrl = "https://gx7htjb4xp.feishu.cn/wiki/LrJLwt06SiCkDpklzK5cF1OSnre";

function SidebarLink({ href, label }: { href: string; label: string }) {
    return (
        <a href={href} target="_blank" rel="noopener noreferrer" style={{ color: "inherit" }} className="inline-flex items-center gap-0.5 align-bottom font-medium underline-offset-2 hover:underline">
            {label}
            <ArrowUpRight size={13} aria-hidden="true" />
        </a>
    );
}

export function StudioAuthor({ collapsed }: { collapsed: boolean }) {
    const { i18n } = useTranslation();
    const zh = i18n.language.startsWith("zh");
    const title = zh ? "交流与使用说明" : "Community and user guide";
    const content = (
        <div className="max-w-52 space-y-1.5 text-xs leading-5 text-foreground/80">
            <nav aria-label={title} className="space-y-1">
                <div>
                    {zh ? "欢迎加入" : "Join the "}
                    <SidebarLink href={douyinUrl} label={zh ? "抖音交流群" : "Douyin community"} />
                </div>
                <div>
                    <SidebarLink href={guideUrl} label={zh ? "使用说明" : "User guide"} />
                </div>
            </nav>
            <div className="text-balance text-[11px] leading-4 text-red-500 dark:text-red-400">
                {zh ? "禁止基于此创作台做二次开发和发布。" : "Further development and redistribution of this studio are prohibited."}
            </div>
        </div>
    );
    return collapsed ? (
        <Popover placement="rightBottom" content={content} trigger={["click", "hover"]}>
            <button type="button" className="grid h-9 w-full place-items-center" aria-label={title}>
                <Info size={16} />
            </button>
        </Popover>
    ) : (
        <div className="mb-2 max-h-[28vh] overflow-auto border-b border-foreground/10 px-3 pb-3">{content}</div>
    );
}
