import { useEffect, useState } from "react";
import { api, errorText, type TreeNode } from "./api";
import { locale, t } from "./i18n";

interface Emergency {
  campaign_id: number;
  title: string;
  node_id: number;
  node_name: string;
  started_at: string;
  media_id: number;
  can_stop: boolean;
}

interface Info {
  active: Emergency[];
  can_start: boolean;
}

// Labels are Bulgarian keys, translated where shown.
const READY = ["Затворено днес", "Връщаме се след 10 минути", "Затворено поради технически проблем", "Инвентаризация"];
const THEMES: [string, string][] = [["red", "Червено"], ["yellow", "Жълто"], ["dark", "Тъмно"], ["brand", "Цветовете на бранда"]];

/** One click puts a message on every screen under the node, over everything else. */
export function EmergencyCard({ node }: { node: TreeNode }) {
  const [info, setInfo] = useState<Info | null>(null);
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  const [theme, setTheme] = useState("red");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    setOpen(false);
    api<Info>("GET", `/api/nodes/${node.id}/emergency`).then(setInfo).catch(() => setInfo(null));
  }, [node.id]);

  if (!info || (!info.can_start && info.active.length === 0)) return null;

  async function run(fn: () => Promise<Info>) {
    setBusy(true);
    setError("");
    try {
      setInfo(await fn());
      setOpen(false);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const start = () => confirm(t("Съобщението веднага покрива всичко на екраните в „{name}“ и под него, докато не го спрете. Продължаваме?", { name: node.name })) &&
    run(() => api<Info>("POST", `/api/nodes/${node.id}/emergency`, { title, text, theme }));

  return (
    <div className={"card emergency" + (info.active.length ? " on" : "")}>
      {info.active.map((e) => (
        <div key={e.campaign_id} className="title-row">
          <strong>🚨 {t("На екраните: „{title}“", { title: e.title })}</strong>
          <span className="muted small">
            {e.node_id !== node.id && t("от „{name}“", { name: e.node_name }) + " · "}
            {t("от {when}", { when: new Date(e.started_at).toLocaleString(locale()) })}
          </span>
          <span className="spacer" />
          {e.can_stop && (
            <button className="primary" disabled={busy}
              onClick={() => run(() => api<Info>("DELETE", `/api/nodes/${node.id}/emergency/${e.campaign_id}`))}>{t("Спри съобщението")}</button>
          )}
        </div>
      ))}
      {info.can_start && !open && (
        <div className="title-row">
          {info.active.length === 0 && <span className="muted small">{t("Затворено, авария, връщаме се след малко — съобщение на всички екрани тук с едно натискане.")}</span>}
          <span className="spacer" />
          <button className="ghost danger" onClick={() => setOpen(true)}>🚨 {t("Спешно съобщение")}</button>
        </div>
      )}
      {open && (
        <div className="emergency-form">
          <div className="inline-form">
            {READY.map((r) => <button key={r} type="button" className="ghost" onClick={() => setTitle(t(r))}>{t(r)}</button>)}
          </div>
          <label>{t("Съобщение")}<input value={title} maxLength={80} autoFocus onChange={(e) => setTitle(e.target.value)} /></label>
          <label>{t("Ред под него (по желание)")}<input value={text} maxLength={160} onChange={(e) => setText(e.target.value)}
            placeholder={t("напр. „Извиняваме се за неудобството“")} /></label>
          <div className="inline-form">
            {THEMES.map(([v, l]) => (
              <label key={v} className="radio"><input type="radio" checked={theme === v} onChange={() => setTheme(v)} /> {t(l)}</label>
            ))}
          </div>
          <div className="inline-form">
            <button className="primary danger-bg" disabled={busy || !title.trim()} onClick={start}>
              {busy ? t("Изпращане…") : t("Покажи на всички екрани тук")}
            </button>
            <button className="ghost" onClick={() => setOpen(false)}>{t("Отказ")}</button>
          </div>
          <p className="muted small">{t("Екраните го показват при следващата си проверка — Marquee Player обикновено до няколко секунди. Спира се оттук с един бутон.")}</p>
        </div>
      )}
      {error && <div className="error">{error}</div>}
    </div>
  );
}
