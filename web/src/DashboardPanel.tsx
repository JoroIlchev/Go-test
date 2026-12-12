import { useEffect, useState, type ReactNode } from "react";
import { api, type Device, type DeviceContent, type TreeNode } from "./api";
import { ago, deviceState, type TreeIndex, updatesHeld } from "./model";
import { downloadErrors } from "./DeviceContent";
import type { Selection } from "./App";
import { t } from "./i18n";

/** What every screen the user sees is meant to play and has got, gathered
 *  from the content of each of the user's top nodes. */
function useAllContent(roots: TreeNode[], serverTime: string): Map<number, DeviceContent> | undefined {
  const [content, setContent] = useState<Map<number, DeviceContent>>();
  const key = roots.map((n) => n.id).join(",");
  useEffect(() => {
    let live = true;
    Promise.all(roots.map((n) => api<DeviceContent[]>("GET", `/api/nodes/${n.id}/content`)))
      .then((lists) => { if (live) setContent(new Map(lists.flat().map((c) => [c.device_id, c]))); })
      .catch(() => { if (live) setContent(undefined); });
    return () => { live = false; };
    // The roots change only with the tree, which serverTime follows.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, serverTime]);
  return content;
}

/** The start page: the screens that need someone, by what is wrong, so
 *  nobody has to open every site to find them. */
export function DashboardPanel({ idx, serverTime, playerApp, onSelect }: {
  idx: TreeIndex; serverTime: string; playerApp?: string; onSelect: (s: Selection) => void;
}) {
  const roots = (idx.children.get(null) ?? []).filter((n) => !n.house);
  const content = useAllContent(roots, serverTime);
  const screens = roots.flatMap((n) => idx.devicesUnder(n)).filter((d) => d.status !== "pending");
  const state = (d: Device) => deviceState(d, serverTime);

  const offline = screens.filter((d) => state(d) === "offline");
  const never = screens.filter((d) => state(d) === "never");
  const active = screens.filter((d) => d.status === "active" && d.node_id !== null);
  const of = (d: Device) => content?.get(d.id);
  const empty = active.filter((d) => of(d) && of(d)!.campaigns.length === 0);
  const missing = active.filter((d) => of(d)?.campaigns.some((c) => !c.received));
  const downloading = active.filter((d) => { const f = of(d)?.files; return !!f && f.ready < f.total; });
  // Screens the operator keeps on their version are not behind by mistake.
  const old = active.filter((d) => !!playerApp && !!d.info?.app && d.info.app !== playerApp && !updatesHeld(idx, d));
  const online = screens.filter((d) => state(d) === "online").length;
  const problems = new Set([...offline, ...never, ...empty, ...missing, ...downloading, ...old].map((d) => d.id)).size;

  const site = (d: Device) => {
    const s = d.node_id !== null ? idx.byId.get(d.node_id) : undefined;
    return s ? idx.label(s) : "";
  };
  const percent = (d: Device) => {
    const f = of(d)?.files;
    return f?.total_bytes ? ` · ${Math.floor((100 * (f.done_bytes ?? 0)) / f.total_bytes)}%` : "";
  };

  return (
    <section>
      <h2>{t("Табло")}</h2>
      <div className="tiles">
        <Tile n={screens.length} label={t("екрана")} />
        <Tile n={online} label={t("онлайн")} tone="ok" />
        <Tile n={offline.length} label={t("офлайн")} tone={offline.length ? "bad" : undefined} />
        <Tile n={problems} label={t("искат внимание")} tone={problems ? "warn" : "ok"} />
      </div>
      {screens.length === 0 && <p className="muted">{t("Още няма свързани екрани.")}</p>}
      {screens.length > 0 && problems === 0 && content && <div className="card"><p className="ok">✓ {t("Всички екрани са онлайн и имат каквото трябва да показват.")}</p></div>}

      <Problem title={t("Офлайн")} hint={t("Не са се обадили в уговореното време: показват последното, което са получили, но не взимат промени. Проверете тока и интернета в обекта.")}
        devices={offline} site={site} onSelect={onSelect} detail={(d) => t("последно {when}", { when: ago(d.last_seen_at, serverTime) })} />
      <Problem title={t("Не са се свързвали")} hint={t("Добавени са, но плейърът още не се е обадил.")}
        devices={never} site={site} onSelect={onSelect} />
      <Problem title={t("Без кампания")} hint={t("За днес и утре няма насрочено нищо за тях: екранът е празен. Резервна кампания на ниво клиент покрива такива екрани.")}
        devices={empty} site={site} onSelect={onSelect} />
      <Problem title={t("Не са получили последната версия")} hint={t("Публикувана е промяна, но екранът не е проверил след това. Ще я вземе при следващата си проверка.")}
        devices={missing} site={site} onSelect={onSelect}
        detail={(d) => (of(d)?.campaigns ?? []).filter((c) => !c.received).map((c) => c.name ? `${c.name} v${c.number}` : t("Реклама на оператора")).join(", ")} />
      <Problem title={t("Теглят файлове")} hint={t("Още не са изтеглили всичко; новото тръгва, щом пристигне. Червено — тегленето пропада.")}
        devices={downloading} site={site} onSelect={onSelect}
        bad={(d) => !!of(d)?.files?.error}
        detail={(d) => {
          const c = of(d)!;
          const err = c.files?.error ? " · ⚠ " + t(downloadErrors[c.files.error]) : "";
          return t("{ready} от {total} файла", { ready: c.files!.ready, total: c.files!.total }) + percent(d) + (c.downloading ? ` · „${c.downloading}“` : "") + err;
        }} />
      <Problem title={t("Стара версия на плейъра")} hint={t("Ще се обновят сами; ако обновяването е „с потвърждение на екрана“, някой трябва да натисне „Инсталирай“ на екрана.")}
        devices={old} site={site} onSelect={onSelect} detail={(d) => t("{has}, а актуалната е {latest}", { has: d.info!.app, latest: playerApp! })} />
      {!content && screens.length > 0 && <p className="muted small">{t("Зареждане…")}</p>}
    </section>
  );
}

function Tile({ n, label, tone }: { n: number; label: string; tone?: "ok" | "warn" | "bad" }) {
  return <div className={"tile" + (tone ? " " + tone : "")}><div className="tile-n">{n}</div><div className="tile-label">{label}</div></div>;
}

function Problem({ title, hint, devices, site, detail, bad, onSelect }: {
  title: string; hint: string; devices: Device[]; site: (d: Device) => string; detail?: (d: Device) => ReactNode;
  bad?: (d: Device) => boolean; onSelect: (s: Selection) => void;
}) {
  if (devices.length === 0) return null;
  return (
    <div className="card">
      <h3>{title} <span className="count warn">{devices.length}</span></h3>
      <p className="muted small">{hint}</p>
      <table className="table">
        <tbody>
          {devices.map((d) => (
            <tr key={d.id} onClick={() => onSelect({ type: "device", id: d.id })} style={{ cursor: "pointer" }}>
              <td style={{ width: "28%" }}><button className="link">{d.name || t("Без име")}</button></td>
              <td className="muted small" style={{ width: "32%" }}>{site(d)}</td>
              <td className={"small" + (bad?.(d) ? " danger" : "")}>{detail?.(d)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
