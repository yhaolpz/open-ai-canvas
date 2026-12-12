import { useEffect, useRef, useState } from "react";
import { Alert, Button, Card, Checkbox, Space, Typography } from "antd";
import { Archive, Download, FileCheck2, Upload } from "lucide-react";
import { useTranslation } from "react-i18next";
import { AdminPageFrame } from "./components/admin-shell";
import { apiBaseURL } from "@/services/api/request";

const scope = [
  ["drama", "短剧项目", "Drama projects"], ["canvas", "自由画布", "Canvases"],
  ["assets", "资产库", "Assets"], ["conversations", "创作与助手对话", "Chats and assistant"],
  ["history", "创作历史", "Creation history"], ["skills", "已安装技能", "Installed skills"],
  ["prompts", "提示词偏好", "Prompt preferences"], ["memory", "AI 记忆", "AI memory"],
] as const;
const all = scope.map(([id]) => id);
type Group = typeof all[number];
type Check = { groups: Group[]; hash: string; files: number; records: number; added: number; skipped: number; newFiles: number };
const size = (n: number) => n < 1048576 ? Math.ceil(n / 1024) + " KB" : (n / 1048576).toFixed(1) + " MB";

export default function StudioMigrationPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.toLowerCase().startsWith("zh");
  const text = (cn: string, en: string) => zh ? cn : en;
  const [selected, setSelected] = useState<Group[]>(all);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [archive, setArchive] = useState<{ url: string; name: string; bytes: number }>();
  const [file, setFile] = useState<File>();
  const [check, setCheck] = useState<Check>();
  const [restored, setRestored] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  useEffect(() => () => { if (archive) URL.revokeObjectURL(archive.url); }, [archive]);
  const [progress, setProgress] = useState(0);
  const staged = useRef("");
  const api = apiBaseURL.replace(/\/$/, "") + "/studio/migration/";
  function discard() {
    const id = staged.current;
    staged.current = "";
    if (id) void fetch(api + "discard", { method: "POST", keepalive: true,
      headers: { "X-Ahab-Migration": "1", "X-Ahab-Transfer": id } }).catch(() => {});
  }
  useEffect(() => () => discard(), []);
  async function upload(zip: File) {
    if (!zip.size || zip.size > 31 * 1024 ** 3) throw new Error(text("ZIP 为空或过大", "ZIP is empty or too large"));
    const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, "0")).join("");
    staged.current = id;
    const chunkSize = 4 * 1024 ** 2;
    for (let offset = 0; offset < zip.size; offset += chunkSize) {
      const end = Math.min(zip.size, offset + chunkSize);
      for (let attempt = 0; ; attempt++) {
        if (staged.current !== id) throw new Error(text("上传已取消", "Upload canceled"));
        const reply = await fetch(api + "upload", { method: "POST", headers: {
          "X-Ahab-Migration": "1", "X-Ahab-Transfer": id, "X-Ahab-Size": String(zip.size),
          "X-Ahab-Offset": String(offset), "Content-Type": "application/octet-stream",
        }, body: zip.slice(offset, end) }).catch(() => null);
        if (reply?.ok && (await reply.json().catch(() => null))?.received === end) break;
        if (attempt === 2 || (reply && reply.status >= 400 && reply.status < 500 && reply.status !== 408)) {
          const reason = await reply?.json().catch(() => null);
          throw new Error(reason?.error || text("上传中断，请重选文件", "Upload interrupted. Select the file again."));
        }
        await new Promise(resolve => setTimeout(resolve, 500 * (attempt + 1)));
      }
      setProgress(Math.floor(end * 100 / zip.size));
    }
  }
  async function transfer(action: "export" | "preview" | "import", zip?: File) {
    if (busy || (action === "import" && !check)) return;
    setBusy(action); setError("");
    if (action === "export") setArchive(undefined);
    else if (action === "preview") { discard(); setProgress(0); setFile(zip); setCheck(undefined); setRestored(false); }
    try {
      if (action === "preview" && zip) await upload(zip);
      const response = await fetch(api + action, {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": zip ? "application/zip" : "application/json", "X-Ahab-Migration": "1",
          ...(zip ? { "X-Ahab-Transfer": staged.current, "X-Ahab-Size": String(zip.size) } : {}),
          ...(action === "import" ? { "X-Ahab-Verified": check!.hash } : {}) },
        body: zip ? undefined : JSON.stringify({ groups: selected }),
      });
      if (!response.ok) {
        const body = await response.json().catch(() => null);
        throw new Error(body?.error || text("迁移请求失败，状态码 ", "Request failed with status ") + response.status);
      }
      if (action === "export") {
        if (!response.headers.get("content-type")?.includes("zip")) throw new Error(text("未收到 ZIP 文件", "Expected a ZIP file"));
        const blob = await response.blob();
        setArchive({ url: URL.createObjectURL(blob), bytes: blob.size, name: "Ahab-" + new Date().toISOString().replace(/[:.]/g, "-") + ".zip" });
      } else {
        const result = await response.json() as Check;
        if (!result.hash || !Array.isArray(result.groups)) throw new Error(text("校验结果无效", "Invalid archive report"));
        if (action === "import" || (!result.added && !result.newFiles)) staged.current = "";
        setCheck(result); setRestored(action === "import");
      }
    } catch (e) {
      if (zip) { discard(); setCheck(undefined); }
      setError(e instanceof Error ? e.message : text("操作失败", "Operation failed")); }
    finally { setBusy(""); }
  }
  function select(next: Group[]) { setSelected(next); setArchive(undefined); setError(""); }
  return <AdminPageFrame scroll title={text("数据迁移", "Data migration")} description={text("把作品和关联文件一起迁移到另一台 Ahab 创作台。", "Move your work and linked files to another Ahab studio.")}>
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-5 pb-6">
      <Card title={<Space><Archive size={17} />{text("导出数据", "Export data")}</Space>} extra={<Checkbox disabled={!!busy} checked={selected.length === all.length} indeterminate={!!selected.length && selected.length < all.length} onChange={e => select(e.target.checked ? all : [])}>{text("全选", "Select all")}</Checkbox>}>
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          {scope.map(([key, cn, en]) => <Checkbox key={key} checked={selected.includes(key)} disabled={!!busy} onChange={e => select(e.target.checked ? [...selected, key] : selected.filter(k => k !== key))}>{text(cn, en)}</Checkbox>)}
        </div>
        <div className="my-5"><Typography.Text type="secondary">{text("导出已保存到当前实例的内容和关联文件，请先确认其他标签页已同步。个人模型渠道和密钥不参与迁移。请妥善保管含对话和记忆的 ZIP。", "Only data saved on this instance and linked files are included. Let other tabs finish syncing first. Personal model channels and credentials are excluded. Keep the ZIP private.")}</Typography.Text></div>
        <Space wrap>
          <Button type="primary" icon={<Download size={16} />} loading={busy === "export"} disabled={!selected.length || !!busy} onClick={() => void transfer("export")}>{text("打包导出", "Create archive")}</Button>
          {archive && <Button type="link" href={archive.url} download={archive.name}>{text("下载 ZIP", "Download ZIP")} · {size(archive.bytes)}</Button>}
        </Space>
      </Card>
      <Card title={<Space><Upload size={17} />{text("导入数据", "Import data")}</Space>}>
        <div className="flex flex-col gap-4">
          <Typography.Text type="secondary">{text("先校验，再确认导入。重复内容自动跳过，同一记录或文件有不同版本时会停止导入。只导入自己信任的备份。", "Verify before importing. Duplicates are skipped and conflicting versions stop the import. Only use trusted backups.")}</Typography.Text>
          <input ref={picker} type="file" hidden accept=".zip,application/zip" onChange={e => { const f = e.currentTarget.files?.[0]; e.currentTarget.value = ""; if (f) void transfer("preview", f); }} />
          <Space wrap><Button disabled={!!busy} loading={busy === "preview"} icon={<FileCheck2 size={16} />} onClick={() => picker.current?.click()}>{text("选择 ZIP 并校验", "Choose ZIP and verify")}</Button>
            {file && <Typography.Text type="secondary">{file.name} · {size(file.size)}</Typography.Text>}
          </Space>
          {busy === "preview" && <div role="status"><Typography.Text type="secondary">{progress < 100 ? text("正在上传 ", "Uploading ") + progress + "%" : text("正在校验记录和文件…", "Verifying records and files…")}</Typography.Text></div>}
          {check && <Alert type={restored ? "success" : "info"} showIcon message={restored ? text("导入完成，请刷新创作台查看。", "Import complete. Refresh to view your work.") : text("校验通过，尚未写入。", "Verified. Nothing has been written.")} description={<div className="flex flex-col gap-2">
            <div>{scope.filter(([id]) => check.groups.includes(id)).map(([,cn,en]) => text(cn,en)).join(zh ? "、" : ", ")}</div>
            <div>{zh ? "共 " + check.records + " 条记录、" + check.files + " 个文件。新增 " + check.added + " 条记录、" + check.newFiles + " 个文件，跳过 " + check.skipped + " 条重复记录。" : check.records + " records and " + check.files + " files. New records " + check.added + ", new files " + check.newFiles + ", skipped records " + check.skipped + "."}</div>
          </div>} />}
          {file && check && !restored && <div><Button type="primary" disabled={!!busy || (!check.added && !check.newFiles)} loading={busy === "import"} onClick={() => void transfer("import", file)}>{text("确认导入", "Confirm import")}</Button></div>}
        </div>
      </Card>
      {error && <Alert type="error" showIcon message={error} />}
    </div>
  </AdminPageFrame>;
}
