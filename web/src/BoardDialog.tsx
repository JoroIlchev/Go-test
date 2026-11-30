import { useEffect, useState } from "react";
import { api, errorText, type Board, type BoardRow, type Media, type NodeBrand } from "./api";
import { FONTS } from "./SlideshowDialog";
import { t } from "./i18n";

interface Props {
  nodeId: number;
  /** Pictures usable as a background: owned by the node or above it. */
  library: Media[];
  /** Set to edit an existing board in place. */
  edit?: Media;
  onClose: () => void;
  onSaved: (m: Media) => void;
}

// Labels are Bulgarian keys, translated where shown.
const SIZES: [string, string][] = [
  ["1920x1080", "Хоризонтален екран (1920×1080)"],
  ["1080x1920", "Вертикален екран (1080×1920)"],
  ["634x1080", "Странична зона 1/3 вляво или вдясно (634×1080)"],
  ["480x1080", "Странична зона 1/4 вляво или вдясно (480×1080)"],
  ["1920x270", "Лента отгоре или отдолу 1/4 (1920×270)"],
];

const r = (name: string, value = ""): BoardRow => ({ name, value });
const TEMPLATES: [string, Pick<Board, "title" | "rows" | "footer">][] = [
  ["Меню", { title: "Обедно меню", footer: "Всеки ден от 12:00 до 15:00",
    rows: [r("Супа на деня", "4,50 лв."), r("Основно ястие", "9,90 лв."), r("Салата", "6,80 лв."), r("Десерт", "3,90 лв.")] }],
  ["Ценоразпис", { title: "Ценоразпис", footer: "",
    rows: [r("Еднократно посещение", "15 лв."), r("Карта 8 посещения", "80 лв."), r("Месечна карта", "65 лв."), r("Персонална тренировка", "30 лв.")] }],
  ["Работно време", { title: "Работно време", footer: "",
    rows: [r("Понеделник – Петък", "07:00 – 22:00"), r("Събота", "09:00 – 20:00"), r("Неделя", "почивен ден")] }],
  ["График на тренировките", { title: "Днес в залата", footer: "Запазете място на рецепцията",
    rows: [r("07:00", "Йога"), r("12:15", "Пилатес"), r("18:30", "Кросфит"), r("20:00", "Зумба")] }],
  ["Празно", { title: "", footer: "", rows: [r(""), r("")] }],
];

const MAX_ROWS = 30;
const len = (s: string) => [...s.trim()].length;

/** Where everything goes, as the hub draws it (media/board.go). */
function layout(b: Board) {
  const w = b.w, h = b.h;
  const margin = Math.floor((Math.min(w, h) * 6) / 100);
  const fitWidth = (runes: number) => Math.floor((w - 2 * margin) / (0.58 * Math.max(runes, 1)));
  let top = margin, bottom = h - margin;
  let footer: { y: number; fs: number } | undefined;
  if (b.footer?.trim()) {
    const fs = Math.max(12, Math.min(Math.floor((h * 4) / 100), fitWidth(len(b.footer))));
    bottom -= fs;
    footer = { y: bottom, fs };
    bottom -= Math.floor(fs / 2);
  }
  const rows = b.rows.filter((x) => x.name.trim() || x.value?.trim());
  let titleFS = 0, titleH = 0;
  if (b.title.trim()) {
    titleFS = Math.min(Math.floor((h * 11) / 100), Math.floor((w * 12) / 100), fitWidth(len(b.title)));
    titleH = rows.length ? Math.floor((titleFS * 3) / 2) : titleFS;
  }
  let fs = 0, rowH = 0;
  if (rows.length) {
    const longest = Math.max(...rows.map((x) => len(x.name) + len(x.value ?? "") + 3));
    rowH = (bottom - top - titleH) / rows.length;
    fs = Math.min(Math.floor(rowH * 0.55), Math.floor((h * 7) / 100), fitWidth(longest));
    if (titleFS) fs = Math.min(fs, Math.floor((titleFS * 3) / 4));
    fs = Math.max(fs, 10);
    rowH = Math.min(rowH, fs * 2.2);
  }
  top += Math.trunc((bottom - top - titleH - Math.trunc(rowH * rows.length)) / 2);
  const title = titleFS ? { y: top, fs: titleFS } : undefined;
  top += titleH;
  return { margin, footer, title, rows, fs, rowH, top };
}

function Preview({ b, bg }: { b: Board; bg?: Media }) {
  const L = layout(b);
  const family = FONTS.find((f) => f[0] === b.font)?.[2] ?? "sans-serif";
  return (
    <svg className="board-preview" viewBox={`0 0 ${b.w} ${b.h}`} style={{ aspectRatio: `${b.w} / ${b.h}` }} fontFamily={family} fontWeight={700}>
      <rect width={b.w} height={b.h} fill={b.background} />
      {bg && <>
        <image href={`/api/media/${bg.id}/file?v=${bg.sha256.slice(0, 12)}`} width={b.w} height={b.h} preserveAspectRatio="xMidYMid slice" />
        <rect width={b.w} height={b.h} fill="#000" opacity={0.6} />
      </>}
      {L.title && <text x={b.w / 2} y={L.title.y + L.title.fs * 0.9} fontSize={L.title.fs} fill={b.title_color} textAnchor="middle">{b.title.trim()}</text>}
      {L.rows.map((row, i) => {
        const rowTop = L.top + L.rowH * i;
        const base = rowTop + L.rowH / 2 + L.fs * 0.35;
        return (
          <g key={i}>
            {i > 0 && <rect x={L.margin} y={rowTop} width={b.w - 2 * L.margin} height={Math.max(1, Math.floor(L.fs / 20))} fill={b.value_color} opacity={0.3} />}
            <text x={L.margin} y={base} fontSize={L.fs} fill={b.text_color}>{row.name.trim()}</text>
            <text x={b.w - L.margin} y={base} fontSize={L.fs} fill={b.value_color} textAnchor="end">{row.value?.trim()}</text>
          </g>
        );
      })}
      {L.footer && <text x={b.w / 2} y={L.footer.y + L.footer.fs * 0.9} fontSize={L.footer.fs} fill={b.text_color} textAnchor="middle">{b.footer?.trim()}</text>}
    </svg>
  );
}

function ColorField({ label, value, brand, onChange }: { label: string; value: string; brand: string[]; onChange: (c: string) => void }) {
  return (
    <div className="swatches">
      <span className="small board-color-label">{label}</span>
      {brand.map((c) => (
        <button key={c} type="button" className={"swatch" + (value === c ? " on" : "")} style={{ background: c }} onClick={() => onChange(c)} aria-label={c} />
      ))}
      <input type="color" value={value} onChange={(e) => onChange(e.target.value)} title={t("Друг цвят")} />
    </div>
  );
}

/** Makes or edits a picture drawn from text: menu, price list, hours, timetable. */
export function BoardDialog({ nodeId, library, edit, onClose, onSaved }: Props) {
  const images = library.filter((m) => m.kind === "image" && m.status === "ready" && m.id !== edit?.id);
  const [name, setName] = useState(edit?.name ?? "");
  const [b, setB] = useState<Board>({
    w: 1920, h: 1080, ...TEMPLATES[0][1], font: "arial", background: "#111827", title_color: "#ffffff", text_color: "#ffffff", value_color: "#ffcc00",
  });
  const [brand, setBrand] = useState<string[]>([]);
  const [custom, setCustom] = useState(false);
  const [loaded, setLoaded] = useState(!edit);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const set = (p: Partial<Board>) => setB((cur) => ({ ...cur, ...p }));

  useEffect(() => {
    api<NodeBrand>("GET", `/api/nodes/${nodeId}/brand`).then((nb) => {
      setBrand(nb.brand.colors);
      if (edit) return;
      // A new board starts in the client's font and colours.
      const [first, second] = nb.brand.colors;
      setB((cur) => ({ ...cur, font: nb.brand.font ?? cur.font, background: first ?? cur.background, value_color: second ?? cur.value_color }));
    }).catch(() => {});
    if (edit) {
      api<{ name: string; board: Board }>("GET", `/api/media/${edit.id}/board`).then((r) => {
        setB({ ...r.board, footer: r.board.footer ?? "" });
        setCustom(!SIZES.some(([v]) => v === `${r.board.w}x${r.board.h}`));
        setLoaded(true);
      }).catch((e) => setError(errorText(e)));
    }
  }, [nodeId, edit]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const rows = b.rows;
  const setRow = (i: number, p: Partial<BoardRow>) => set({ rows: rows.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  const move = (i: number, to: number) => { const n = [...rows]; [n[i], n[to]] = [n[to], n[i]]; set({ rows: n }); };
  const sizeKey = custom ? "custom" : `${b.w}x${b.h}`;
  const bg = b.image_id ? library.find((m) => m.id === b.image_id) : undefined;
  const empty = !b.title.trim() && !rows.some((x) => x.name.trim() || x.value?.trim());

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const board = { ...b, rows: rows.filter((x) => x.name.trim() || x.value?.trim()) };
      const m = edit
        ? await api<Media>("PUT", `/api/media/${edit.id}/board`, { board })
        : await api<Media>("POST", "/api/media/board", { node_id: nodeId, name: name.trim() || b.title.trim(), board });
      onSaved(m);
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  }

  return (
    <div className="modal-back" onClick={onClose}>
      <div className="modal wide" onClick={(e) => e.stopPropagation()}>
        <div className="title-row">
          <h3>📋 {edit ? t("Редактирай таблото") : t("Табло с текст")}</h3>
          <span className="spacer" />
          <button className="ghost" onClick={onClose}>{t("Затвори")}</button>
        </div>
        {!loaded ? <p className="muted">{error || t("Зареждане…")}</p> : (
          <div className="ss-grid">
            <div>
              {!edit && (
                <>
                  <div className="inline-form board-templates">
                    <span className="small">{t("Започни от:")}</span>
                    {TEMPLATES.map(([label, tpl]) => (
                      <button key={label} className="ghost" type="button"
                        onClick={() => set({ title: t(tpl.title), footer: t(tpl.footer ?? ""), rows: tpl.rows.map((x) => ({ name: t(x.name), value: t(x.value ?? "") })) })}>
                        {t(label)}
                      </button>
                    ))}
                  </div>
                  <label>{t("Име във библиотеката")}<input value={name} placeholder={b.title || t("Табло")} onChange={(e) => setName(e.target.value)} /></label>
                </>
              )}
              <label>{t("Заглавие")}<input value={b.title} maxLength={80} onChange={(e) => set({ title: e.target.value })} /></label>
              <h4>{t("Редове")}</h4>
              <ol className="board-rows">
                {rows.map((row, i) => (
                  <li key={i}>
                    <input value={row.name} maxLength={60} placeholder={t("Текст (напр. „Кафе“ или „07:00“)")} onChange={(e) => setRow(i, { name: e.target.value })} />
                    <input className="board-value" value={row.value ?? ""} maxLength={30} placeholder={t("Вдясно (напр. „2,50 лв.“)")}
                      onChange={(e) => setRow(i, { value: e.target.value })} />
                    <span className="pl-actions">
                      <button className="ghost icon" type="button" disabled={i === 0} onClick={() => move(i, i - 1)} aria-label={t("Нагоре")}>↑</button>
                      <button className="ghost icon" type="button" disabled={i === rows.length - 1} onClick={() => move(i, i + 1)} aria-label={t("Надолу")}>↓</button>
                      <button className="ghost icon danger" type="button" onClick={() => set({ rows: rows.filter((_, j) => j !== i) })} aria-label={t("Махни")}>✕</button>
                    </span>
                  </li>
                ))}
              </ol>
              {rows.length < MAX_ROWS && <button className="ghost" type="button" onClick={() => set({ rows: [...rows, { name: "", value: "" }] })}>+ {t("Ред")}</button>}
              <label>{t("Бележка отдолу (по желание)")}<input value={b.footer ?? ""} maxLength={160} onChange={(e) => set({ footer: e.target.value })} /></label>
            </div>

            <div className="ss-options">
              <Preview b={b} bg={bg} />
              <label>{t("Размер")}
                <select value={sizeKey} onChange={(e) => {
                  if (e.target.value === "custom") { setCustom(true); return; }
                  setCustom(false);
                  const [w, h] = e.target.value.split("x").map(Number);
                  set({ w, h });
                }}>
                  {SIZES.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                  <option value="custom">{t("Друг размер…")}</option>
                </select>
              </label>
              {custom && (
                <div className="grid2">
                  <label>{t("Ширина (px)")}<input type="number" min={160} max={3840} value={b.w} onChange={(e) => set({ w: Number(e.target.value) })} /></label>
                  <label>{t("Височина (px)")}<input type="number" min={160} max={3840} value={b.h} onChange={(e) => set({ h: Number(e.target.value) })} /></label>
                </div>
              )}
              <p className="muted small">{t("За странична зона изберете размера, който редакторът на кампанията показва под плъзгача.")}</p>
              <label>{t("Шрифт")}
                <select value={b.font} onChange={(e) => set({ font: e.target.value as Board["font"] })}>
                  {FONTS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                </select>
              </label>
              <fieldset>
                <legend>{t("Цветове")}</legend>
                <ColorField label={t("Фон")} value={b.background} brand={brand} onChange={(c) => set({ background: c })} />
                <ColorField label={t("Заглавие")} value={b.title_color} brand={brand} onChange={(c) => set({ title_color: c })} />
                <ColorField label={t("Текст")} value={b.text_color} brand={brand} onChange={(c) => set({ text_color: c })} />
                <ColorField label={t("Вдясно (цени, часове)")} value={b.value_color} brand={brand} onChange={(c) => set({ value_color: c })} />
              </fieldset>
              <label>{t("Снимка за фон (по желание, затъмнена)")}
                <select value={b.image_id ?? 0} onChange={(e) => set({ image_id: Number(e.target.value) || undefined })}>
                  <option value={0}>{t("Без снимка — само цвят")}</option>
                  {images.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
                </select>
              </label>
            </div>
          </div>
        )}
        {error && loaded && <div className="error">{error}</div>}
        <div className="title-row">
          <span className="muted small">
            {edit ? t("Промяната стига до екраните при следващата им проверка, без ново публикуване на кампаниите.")
              : t("Таблото става снимка в библиотеката. Слагате я в кампания или в странична зона като всяка друга снимка.")}
          </span>
          <span className="spacer" />
          <button className="primary" disabled={busy || !loaded || empty} onClick={submit}>
            {busy ? t("Изпращане…") : edit ? t("Запази промените") : t("Направи таблото")}
          </button>
        </div>
      </div>
    </div>
  );
}
