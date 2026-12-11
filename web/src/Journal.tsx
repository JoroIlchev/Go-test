import { useEffect, useState } from "react";
import { api, errorText } from "./api";
import { locale, t } from "./i18n";

interface Entry {
  id: number;
  at: string;
  what: string;
  who: string;
  node_name: string;
  details: string;
}

/** Who did what in the node and below it, newest first, for its admins. */
export function JournalCard({ nodeId }: { nodeId: number }) {
  const [entries, setEntries] = useState<Entry[]>([]);
  const [more, setMore] = useState(false);
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");

  async function load(before = 0) {
    try {
      const r = await api<{ entries: Entry[]; more: boolean }>("GET", `/api/nodes/${nodeId}/journal` + (before ? `?before=${before}` : ""));
      setEntries((cur) => (before ? [...cur, ...r.entries] : r.entries));
      setMore(r.more);
      setError("");
    } catch (e) {
      setError(errorText(e));
    }
  }
  useEffect(() => {
    if (open) load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nodeId, open]);

  return (
    <div className="card">
      <div className="calendar-bar">
        <h3>{t("Журнал")}</h3>
        <span className="spacer" />
        <button className="ghost" onClick={() => setOpen(!open)}>{open ? t("Скрий") : t("Покажи")}</button>
      </div>
      <p className="muted small">{t("Кой какво е публикувал, спрял, изтрил или променил тук и под това звено.")}</p>
      {error && <div className="error">{error}</div>}
      {open && entries.length === 0 && !error && <p className="muted">{t("Още няма записи.")}</p>}
      {open && entries.length > 0 && (
        <table className="table journal">
          <tbody>
            {entries.map((e) => (
              <tr key={e.id}>
                <td className="muted small nowrap">{new Date(e.at).toLocaleString(locale(), { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" })}</td>
                <td className="small">{e.who}</td>
                <td><strong className="small">{e.what}</strong>{e.details && <span className="small"> · {e.details}</span>}</td>
                <td className="muted small">{e.node_name}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {open && more && <button className="ghost" onClick={() => load(entries[entries.length - 1].id)}>{t("По-стари")}</button>}
    </div>
  );
}
