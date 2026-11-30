import { useEffect, useState, type CSSProperties } from "react";
import type { CampaignSpec, CampaignZone, Media } from "./api";
import { t } from "./i18n";

const SIDES: [CampaignZone["side"], string][] = [["right", "Вдясно"], ["left", "Вляво"], ["top", "Отгоре"], ["bottom", "Отдолу"]];
const PRESETS: [number, string][] = [[25, "1/4"], [33, "1/3"], [50, "1/2"]];
export const MIN_ZONE = 15;
export const MAX_ZONE = 50;
const DEFAULT_ZONE_S = 15;

/** Where the playlist and the zone sit on the screen, in % of it. */
export function zoneRects(z: Pick<CampaignZone, "side" | "percent">): { main: CSSProperties; zone: CSSProperties } {
  const p = z.percent, rest = 100 - p;
  const box = (x: number, y: number, w: number, h: number): CSSProperties =>
    ({ position: "absolute", left: `${x}%`, top: `${y}%`, width: `${w}%`, height: `${h}%` });
  switch (z.side) {
    case "left": return { zone: box(0, 0, p, 100), main: box(p, 0, rest, 100) };
    case "top": return { zone: box(0, 0, 100, p), main: box(0, p, 100, rest) };
    case "bottom": return { main: box(0, 0, 100, rest), zone: box(0, rest, 100, p) };
    default: return { main: box(0, 0, rest, 100), zone: box(rest, 0, p, 100) };
  }
}

/** Pixel sizes of both parts on a landscape Full HD screen. */
function pixels(z: CampaignZone): [string, string] {
  const vertical = z.side === "left" || z.side === "right";
  const zw = vertical ? Math.round((1920 * z.percent) / 100) : 1920;
  const zh = vertical ? 1080 : Math.round((1080 * z.percent) / 100);
  const mw = vertical ? 1920 - zw : 1920;
  const mh = vertical ? 1080 : 1080 - zh;
  return [`${mw}×${mh}`, `${zw}×${zh}`];
}

/** The campaign's optional side zone: pictures looping beside the playlist. */
export function SideZone({ spec, images, byId, editable, onChange }: {
  spec: CampaignSpec; images: Media[]; byId: Map<number, Media>; editable: boolean;
  onChange: (zone: CampaignZone | undefined) => void;
}) {
  const z = spec.zone;
  const set = (p: Partial<CampaignZone>) => z && onChange({ ...z, ...p });
  const items = z?.items ?? [];
  const setItems = (next: CampaignZone["items"]) => set({ items: next });

  return (
    <div className="card">
      <div className="title-row">
        <h3>{t("Странична зона")}</h3>
        <span className="spacer" />
        <label className="check">
          <input type="checkbox" checked={!!z} disabled={!editable}
            onChange={(e) => onChange(e.target.checked ? { side: "right", percent: 33, fit: "meet", items: [] } : undefined)} />
          {t("Раздели екрана")}
        </label>
      </div>
      {!z && <p className="muted small">{t("Плейлистът заема част от екрана, а до него се въртят снимки — например график, ценоразпис или QR код. Без видео в зоната: евтините устройства пускат само едно видео наведнъж.")}</p>}
      {z && (() => {
        const [main, zone] = pixels(z);
        const rects = zoneRects(z);
        return (
          <div className="zone-grid">
            <div>
              <div className="grid2">
                <label>{t("Къде")}
                  <select value={z.side} disabled={!editable} onChange={(e) => set({ side: e.target.value as CampaignZone["side"] })}>
                    {SIDES.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                  </select>
                </label>
                <label>{t("Снимките в зоната")}
                  <select value={z.fit} disabled={!editable} onChange={(e) => set({ fit: e.target.value as CampaignZone["fit"] })}>
                    <option value="meet">{t("Цялото, с черни ленти при нужда")}</option>
                    <option value="slice">{t("Запълва зоната, изрязва краищата")}</option>
                    <option value="fill">{t("Разтяга се до размера на зоната")}</option>
                  </select>
                </label>
              </div>
              <label>{t("Размер на зоната: {n}% от екрана", { n: z.percent })}
                <input type="range" min={MIN_ZONE} max={MAX_ZONE} value={z.percent} disabled={!editable}
                  onChange={(e) => set({ percent: Number(e.target.value) })} />
              </label>
              <div className="inline-form">
                {PRESETS.map(([p, l]) => (
                  <button key={p} className={"ghost" + (z.percent === p ? " on" : "")} disabled={!editable} onClick={() => set({ percent: p })}>{l}</button>
                ))}
              </div>
              <p className="muted small">
                {t("На хоризонтален Full HD екран: плейлист {main}, зона {zone}. Подгответе снимките за зоната в този размер.", { main, zone })}
              </p>
            </div>
            <div className="zone-layout">
              <div style={rects.main} className="zl-main">{t("Плейлист")}</div>
              <div style={rects.zone} className="zl-zone">{t("Зона")}</div>
            </div>
          </div>
        );
      })()}
      {z && (
        <>
          <h4>{t("Снимки в зоната")}</h4>
          {items.length === 0 ? <div className="empty-playlist">{t("Натиснете снимки отдолу, за да ги добавите.")}</div> : (
            <ol className="playlist">
              {items.map((it, i) => {
                const m = byId.get(it.media_id);
                return (
                  <li key={i}>
                    <span className="pl-num">{i + 1}</span>
                    <span className="pl-thumb">{m?.has_thumb && <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" />}</span>
                    <span className="pl-name">{m?.name ?? `#${it.media_id}`}</span>
                    <label className="dur">
                      <input type="number" min={1} max={3600} value={it.duration_s} disabled={!editable}
                        onChange={(e) => setItems(items.map((x, j) => (j === i ? { ...x, duration_s: Number(e.target.value) } : x)))} /> {t("сек")}
                    </label>
                    {editable && (
                      <span className="pl-actions">
                        <button className="ghost icon" disabled={i === 0} aria-label={t("Нагоре")}
                          onClick={() => { const n = [...items]; [n[i - 1], n[i]] = [n[i], n[i - 1]]; setItems(n); }}>↑</button>
                        <button className="ghost icon" disabled={i === items.length - 1} aria-label={t("Надолу")}
                          onClick={() => { const n = [...items]; [n[i + 1], n[i]] = [n[i], n[i + 1]]; setItems(n); }}>↓</button>
                        <button className="ghost icon danger" aria-label={t("Махни")} onClick={() => setItems(items.filter((_, j) => j !== i))}>✕</button>
                      </span>
                    )}
                  </li>
                );
              })}
            </ol>
          )}
          {editable && (
            <div className="picker-grid small-picks">
              {images.map((m) => (
                <button key={m.id} className="pick" title={m.name} disabled={m.status !== "ready"}
                  onClick={() => setItems([...items, { media_id: m.id, duration_s: DEFAULT_ZONE_S }])}>
                  {m.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" loading="lazy" /> : <span className="thumb-icon">🖼</span>}
                  <span className="pick-name">{m.name}</span>
                </button>
              ))}
              {images.length === 0 && <p className="muted small">{t("Няма готови снимки. Качете ги от раздел „Медия“.")}</p>}
            </div>
          )}
        </>
      )}
    </div>
  );
}

/** The zone's pictures in a loop, for the browser preview. */
export function ZoneLoop({ zone, byId, style }: { zone: CampaignZone; byId: Map<number, Media>; style: CSSProperties }) {
  const items = zone.items.filter((it) => byId.get(it.media_id)?.status === "ready");
  const [i, setI] = useState(0);
  const it = items[i % Math.max(items.length, 1)];
  useEffect(() => {
    if (items.length < 2 || !it) return;
    const timer = setTimeout(() => setI((x) => (x + 1) % items.length), it.duration_s * 1000);
    return () => clearTimeout(timer);
  }, [i, it, items.length]);
  const fit = zone.fit === "fill" ? "fill" : zone.fit === "slice" ? "cover" : "contain";
  return (
    <div style={{ ...style, overflow: "hidden", background: "#000" }}>
      {it && <img src={`/api/media/${it.media_id}/file`} alt="" style={{ objectFit: fit }} />}
    </div>
  );
}
