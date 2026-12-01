import { useEffect, useState } from "react";
import type { CampaignClock, CampaignSpec } from "./api";
import { locale, t } from "./i18n";

// Labels are Bulgarian keys, translated where shown.
const CORNERS: [CampaignClock["corner"], string][] = [["tr", "Горе вдясно"], ["tl", "Горе вляво"], ["br", "Долу вдясно"], ["bl", "Долу вляво"]];
const SIZES: [CampaignClock["size"], string][] = [["s", "Малък"], ["m", "Среден"], ["l", "Голям"]];
// The time's height as a fraction of the screen's short side, as the player draws it.
export const CLOCK_SIZES: Record<CampaignClock["size"], number> = { s: 0.06, m: 0.08, l: 0.11 };

/** The time now, ticking every second, as the clock shows it. */
export function useNow(): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(id);
  }, []);
  return now;
}

/** The clock over the 16:9 campaign preview (its height is 56.25% of the
 *  width), in the corner the player draws it. */
export function ClockFace({ clock }: { clock: CampaignClock }) {
  const now = useNow();
  return (
    <div className={`preview-clock corner-${clock.corner}`} style={{ fontSize: `calc(${CLOCK_SIZES[clock.size]} * 56.25cqw)` }}>
      <div>{now.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit", hour12: false })}</div>
      {clock.date && <div className="preview-clock-date">{now.toLocaleDateString(locale(), { weekday: "long", day: "numeric", month: "long" })}</div>}
    </div>
  );
}

/** Turns the clock in a corner on or off for a campaign. */
export function ClockCard({ spec, editable, onChange }: {
  spec: CampaignSpec; editable: boolean; onChange: (clock: CampaignClock | undefined) => void;
}) {
  const c = spec.clock;
  const set = (p: Partial<CampaignClock>) => c && onChange({ ...c, ...p });
  return (
    <div className="card">
      <div className="title-row">
        <h3>{t("Часовник")}</h3>
        <span className="spacer" />
        <label className="check">
          <input type="checkbox" checked={!!c} disabled={!editable}
            onChange={(e) => onChange(e.target.checked ? { corner: "tr", size: "m", date: false } : undefined)} />
          {t("Покажи часа")}
        </label>
      </div>
      {!c && <p className="muted small">{t("Часът (и датата) в ъгъла, върху всичко от кампанията. Рисува го Marquee Player, по часа на хъба — плейъри на други производители не го показват.")}</p>}
      {c && (
        <div className="grid2">
          <label>{t("Ъгъл")}
            <select value={c.corner} disabled={!editable} onChange={(e) => set({ corner: e.target.value as CampaignClock["corner"] })}>
              {CORNERS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
            </select>
          </label>
          <label>{t("Размер")}
            <select value={c.size} disabled={!editable} onChange={(e) => set({ size: e.target.value as CampaignClock["size"] })}>
              {SIZES.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
            </select>
          </label>
          <label className="check">
            <input type="checkbox" checked={c.date} disabled={!editable} onChange={(e) => set({ date: e.target.checked })} />
            {t("И датата под часа")}
          </label>
        </div>
      )}
    </div>
  );
}
