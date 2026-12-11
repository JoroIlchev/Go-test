import { useEffect, useState } from "react";
import { api, errorText } from "./api";
import type { Selection } from "./App";
import { locale, t } from "./i18n";

interface CalendarCampaign {
  id?: number;
  name?: string;
  number: number;
  house?: boolean;
  emergency?: boolean;
  priority: number;
  screens: number;
  plays: { start: string; end: string }[];
}

interface CalendarData {
  from: string;
  days: number;
  screens: number;
  campaigns: CalendarCampaign[];
}

const DAYS = 14;
const DAY_MS = 86_400_000;

function isoDate(d: Date) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function startOfDay(d: Date) {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

/** What plays under a node, or on one of its screens, day by day for two
 *  weeks: a row per campaign, strongest first, and the hours it plays. */
export function CalendarView({ nodeId, deviceId, onSelect }: { nodeId: number; deviceId?: number; onSelect: (s: Selection) => void }) {
  const [from, setFrom] = useState(() => startOfDay(new Date()));
  const [data, setData] = useState<CalendarData | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let live = true;
    const q = `from=${isoDate(from)}&days=${DAYS}` + (deviceId ? `&device=${deviceId}` : "");
    api<CalendarData>("GET", `/api/nodes/${nodeId}/calendar?${q}`)
      .then((d) => { if (live) { setData(d); setError(""); } })
      .catch((e) => { if (live) setError(errorText(e)); });
    return () => { live = false; };
  }, [nodeId, deviceId, from]);

  const days = Array.from({ length: DAYS }, (_, i) => new Date(from.getFullYear(), from.getMonth(), from.getDate() + i));
  const today = startOfDay(new Date()).getTime();
  const shift = (n: number) => setFrom(new Date(from.getFullYear(), from.getMonth(), from.getDate() + n));
  const hm = (d: Date) => d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
  const dayLabel = (d: Date) => d.toLocaleDateString(locale(), { weekday: "short" });
  const dateLabel = (d: Date) => d.toLocaleDateString(locale(), { day: "2-digit", month: "2-digit" });

  // The hours a campaign plays on the day, "" when it does not.
  const hoursOn = (c: CalendarCampaign, day: Date): { text: string; whole: boolean } => {
    const lo = day.getTime();
    const hi = lo + DAY_MS;
    const parts: string[] = [];
    let whole = false;
    for (const p of c.plays) {
      const s = Math.max(Date.parse(p.start), lo);
      const e = Math.min(Date.parse(p.end), hi);
      if (e <= s) continue;
      if (s === lo && e === hi) whole = true;
      else parts.push(`${s === lo ? "00:00" : hm(new Date(s))}–${e === hi ? "24:00" : hm(new Date(e))}`);
    }
    return { text: whole ? t("цял ден") : parts.join(", "), whole };
  };

  const kind = (c: CalendarCampaign) =>
    c.emergency ? ["Спешно", "emergency"] : c.priority > 0 ? ["Висок", "high"] : c.priority < 0 ? ["Резервен", "fallback"] : null;

  return (
    <div className="card calendar">
      <div className="calendar-bar">
        <h3>{t("Календар")}</h3>
        <span className="spacer" />
        <button className="ghost" onClick={() => shift(-7)} aria-label={t("Седмица назад")}>← 7</button>
        <button className="ghost" onClick={() => setFrom(startOfDay(new Date()))}>{t("Днес")}</button>
        <button className="ghost" onClick={() => shift(7)} aria-label={t("Седмица напред")}>7 →</button>
      </div>
      {error && <div className="error">{error}</div>}
      {data && data.campaigns.length === 0 && <p className="muted">{t("Нищо не е насрочено за тези дни.")}</p>}
      {data && data.campaigns.length > 0 && (
        <div className="calendar-scroll">
          <table className="calendar-table">
            <thead>
              <tr>
                <th className="calendar-name">{t("Кампания")}</th>
                {days.map((d) => (
                  <th key={d.getTime()} className={d.getTime() === today ? "today" : d.getDay() === 0 || d.getDay() === 6 ? "weekend" : ""}>
                    <div>{dayLabel(d)}</div><div className="small">{dateLabel(d)}</div>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.campaigns.map((c, i) => {
                const k = kind(c);
                return (
                  <tr key={c.id ?? `h${i}`}>
                    <td className="calendar-name">
                      {c.id ? <button className="link" onClick={() => onSelect({ type: "campaign", id: c.id! })}>{c.name}</button>
                        : <span>{c.house ? t("Реклама на оператора") : c.name}</span>}
                      {k && <span className={"chip small prio-" + k[1]}>{t(k[0])}</span>}
                      {!deviceId && <div className="muted small">{c.screens === 1 ? t("1 екран") : t("{n} екрана", { n: c.screens })}</div>}
                    </td>
                    {days.map((d) => {
                      const h = hoursOn(c, d);
                      return (
                        <td key={d.getTime()} className={d.getTime() === today ? "today" : ""} title={h.text}>
                          {h.text && <div className={"calendar-bar-cell prio-" + (k ? k[1] : "normal") + (h.whole ? "" : " part")}>{h.whole ? "" : h.text}</div>}
                        </td>
                      );
                    })}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      <p className="muted small">{t("Цветът е приоритетът: висок заменя нормалните, докато върви; резервен върви само когато за екрана няма друго. Час в клетката значи, че кампанията върви само тогава.")}</p>
    </div>
  );
}
