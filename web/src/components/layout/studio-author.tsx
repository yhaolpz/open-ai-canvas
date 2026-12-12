import { useTranslation } from "react-i18next";
import { Popover } from "antd";
import { Info } from "lucide-react";

const links = [["抖音","https://www.douyin.com/user/MS4wLjABAAAApi3ohs8bSI4ythXAd2-OuD8fAqb99vjDrp8rO5FQrz3SG9wvRKYnMCoEARVDOO50"],["B 站","https://space.bilibili.com/259574794/upload/video"],["晨羽智云镜像","https://www.chenyu.cn/api/s/iJuYJ0uv"],["优云智算镜像","https://www.compshare.cn/images/fpyS49wWsqOl?referral_code=Jhdo182mSeiB8uObxJNFIQ"],["仙宫云镜像","https://www.xiangongyun.com/image/detail/cbb85fe8-4cae-47d9-a9de-63706fff2cf3?r=6FSI3J"]] as const;

export function StudioAuthor({ collapsed }: { collapsed: boolean }) {
    const { i18n } = useTranslation();
    const zh = i18n.language.startsWith("zh");
    const title = zh ? "作者 · 程序员 Ahab" : "By Ahab";
    const content = (
        <div className="max-w-52 space-y-1.5 text-xs leading-5 text-foreground/80">
            <p className="font-medium text-foreground/90">{title}</p>
            <p>{zh ? "欢迎加入抖音交流群" : "Join the Douyin community"}</p>
            <nav aria-label={title} className="flex flex-wrap gap-x-3 gap-y-1">
                {links.map(([label, url], i) => (
                    <a key={url} style={{ color: "inherit" }} href={url} rel="noopener noreferrer" target="_blank" className={`hover:underline text-foreground/80 ${i > 1 ? "w-full" : ""}`}>
                        {zh ? label : ["Douyin", "Bilibili", "Chenyu Cloud image", "CompShare image", "Xiangong Cloud image"][i]} ↗
                    </a>
                ))}
            </nav>
            <p className="text-[11px] leading-4 text-red-500 dark:text-red-400">{zh ? "禁止基于此工作流或镜像做二次开发和发布。" : "Derivative development and redistribution of this workflow or image are prohibited."}</p>
        </div>
    );
    return collapsed
        ? <Popover placement="rightBottom" content={content} trigger={["click", "hover"]}><button type="button" className="grid h-9 w-full place-items-center" aria-label={title}><Info size={16}/></button></Popover>
        : <div className="mb-2 max-h-[28vh] overflow-auto border-b border-foreground/10 px-3 pb-3">{content}</div>;
}
