import { useEffect, useState } from "react";
import { api, type DeviceContent, type DownloadError } from "./api";
import { ago } from "./model";
import type { Selection } from "./App";
import { t } from "./i18n";

/** What each screen under the node is meant to play and has got; reloads
 *  with the tree (serverTime changes on every refresh). */
export function useNodeContent(nodeId: number | null, serverTime: string): Map<number, DeviceContent> | undefined {
  const [content, setContent] = useState<Map<number, DeviceContent>>();
  useEffect(() => {
    if (nodeId === null) return;
    let live = true;
    api<DeviceContent[]>("GET", `/api/nodes/${nodeId}/content`)
      .then((list) => { if (live) setContent(new Map(list.map((c) => [c.device_id, c]))); })
      .catch(() => { if (live) setContent(undefined); });
    return () => { live = false; };
  }, [nodeId, serverTime]);
  return content;
}

function missing(c: DeviceContent) {
  return c.campaigns.filter((x) => !x.received).length;
}

function downloading(c: DeviceContent) {
  return !!c.files && c.files.ready < c.files.total;
}

export const downloadErrors: Record<DownloadError, string> = {
  no_space: "няма място на устройството",
  network: "връзката прекъсва, продължава при следващия опит",
  hub: "хъбът не даде файла, опитва пак",
  checksum: "файлът пристигна повреден, тегли го наново",
};

function mb(n: number) {
  return Math.round(n / (1024 * 1024));
}

/** "43% (160 от 372 MB)" while a player that says it downloads. */
function bytesDone(f: NonNullable<DeviceContent["files"]>) {
  if (!f.total_bytes) return "";
  const pct = Math.floor((100 * (f.done_bytes ?? 0)) / f.total_bytes);
  return t("{pct}% ({done} от {total} MB)", { pct, done: mb(f.done_bytes ?? 0), total: mb(f.total_bytes) });
}

/** One line for the device table: has it got everything it should play? */
export function ContentSummary({ c }: { c?: DeviceContent }) {
  if (!c) return <span className="muted">—</span>;
  const n = missing(c);
  if (n > 0) return <span className="danger">⚠ {t("не е получило {n} от {m}", { n, m: c.campaigns.length })}</span>;
  if (c.campaigns.length === 0) return <span className="muted">{t("няма кампании")}</span>;
  if (downloading(c)) {
    const f = c.files!;
    const pct = f.total_bytes ? ` · ${Math.floor((100 * (f.done_bytes ?? 0)) / f.total_bytes)}%` : "";
    const tip = [c.downloading && `„${c.downloading}“`, f.error && t(downloadErrors[f.error])].filter(Boolean).join(" · ");
    return <span className={f.error ? "danger" : "muted"} title={tip || undefined}>
      {f.error && "⚠ "}{t("изтегля {ready} от {total} файла", { ready: f.ready, total: f.total })}{pct}</span>;
  }
  return <span className="ok">✓ {t("всичко е получено")}</span>;
}

function campaignName(x: DeviceContent["campaigns"][number]) {
  if (x.house && !x.name) return t("Реклама на оператора");
  return `${x.name} v${x.number}`;
}

/** The device page's list of campaigns, each received or not. */
export function DeviceContentCard({ c, serverTime, onSelect }: { c?: DeviceContent; serverTime: string; onSelect: (s: Selection) => void }) {
  if (!c) return null;
  const n = missing(c);
  return (
    <div className="card">
      <h3>{t("Кампании на екрана")}</h3>
      {c.campaigns.length === 0 ? <p className="muted">{t("Нищо не е насрочено за този екран днес и утре.")}</p> : (
        <ul className="list">
          {c.campaigns.map((x, i) => (
            <li key={i}>
              {x.id ? <button className="link" onClick={() => onSelect({ type: "campaign", id: x.id! })}>{campaignName(x)}</button> : <span>{campaignName(x)}</span>}
              {x.received ? <span className="ok small">✓ {t("получена")}</span> : <span className="danger small">⚠ {t("не е получена")}</span>}
            </li>
          ))}
        </ul>
      )}
      {n > 0 && <p className="muted small">{t("Екранът ще я получи, щом се свърже с хъба. Дотогава показва предишното съдържание.")}</p>}
      <dl className="facts">
        <dt>{t("Последно ново съдържание")}</dt><dd>{c.served_at ? ago(c.served_at, serverTime) : t("никога")}</dd>
        {c.files && <><dt>{t("Файлове")}</dt><dd className={downloading(c) ? "" : "ok"}>
          {t("{ready} от {total} изтеглени", { ready: c.files.ready, total: c.files.total })}
          {downloading(c) && bytesDone(c.files) && <> · {bytesDone(c.files)}</>}
          {downloading(c) && c.downloading && <div className="muted small">{t("Сега тегли „{name}“", { name: c.downloading })}</div>}
          {downloading(c) && c.files.error && <div className="danger small">⚠ {t(downloadErrors[c.files.error])}</div>}</dd></>}
      </dl>
    </div>
  );
}
