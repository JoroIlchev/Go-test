import { useEffect, useState } from "react";
import { api, errorText, serverText, type Board, type BoardRow, type BoardWeather, type Place, type Media, type NodeBrand } from "./api";
import { familyOf, useFonts, type FontChoice } from "./fonts";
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

/** Days left until the countdown date, as the hub counts them. */
function daysLeft(to: string): number {
  const [y, m, d] = to.split("-").map(Number);
  if (!y) return 0;
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.max(0, Math.round((new Date(y, m - 1, d).getTime() - today.getTime()) / 86400000));
}

/** The board with {дни} / {days} filled in, as it will be drawn today. */
function resolved(b: Board): Board {
  if (!b.count_to) return b;
  const n = String(daysLeft(b.count_to));
  const fill = (s = "") => s.split("{дни}").join(n).split("{days}").join(n);
  return { ...b, title: fill(b.title), subtitle: fill(b.subtitle), footer: fill(b.footer),
    rows: b.rows.map((x) => ({ name: fill(x.name), value: fill(x.value) })) };
}

/** Where everything goes, as the hub draws it (media/board.go). */
function layout(b: Board) {
  const w = b.w, h = b.h;
  const side = Math.min(w, h);
  const margin = Math.floor((side * 6) / 100);
  let left = margin, right = w - margin;
  let top = margin, bottom = h - margin;
  const qrPx = b.qr?.trim() ? Math.floor((side * 26) / 100) : 0;
  const beside = w * 5 >= h * 6;
  if (qrPx && beside) right -= qrPx + margin;
  const fitWidth = (runes: number, width: number) => Math.floor(width / (0.58 * Math.max(runes, 1)));
  let footer: { y: number; fs: number } | undefined;
  if (b.footer?.trim()) {
    const fs = Math.max(12, Math.min(Math.floor((h * 4) / 100), Math.floor((w * 35) / 1000), fitWidth(len(b.footer), right - left)));
    bottom -= fs;
    footer = { y: bottom, fs };
    bottom -= Math.floor(fs / 2);
  }
  let qr: { x: number; y: number; px: number } | undefined;
  if (qrPx) {
    if (beside) qr = { x: w - margin - qrPx, y: h - margin - qrPx, px: qrPx };
    else {
      bottom -= qrPx;
      qr = { x: Math.floor((w - qrPx) / 2), y: bottom, px: qrPx };
      bottom -= Math.floor(margin / 2);
    }
  }
  const rows = b.rows.filter((x) => x.name.trim() || x.value?.trim());
  let titleFS = 0, subFS = 0, headH = 0;
  if (b.title.trim()) {
    titleFS = Math.min(Math.floor((h * 11) / 100), Math.floor((w * 12) / 100), fitWidth(len(b.title), w - 2 * margin));
    headH = titleFS;
  }
  if (b.subtitle?.trim()) {
    subFS = Math.min(Math.floor((h * 6) / 100), fitWidth(len(b.subtitle), w - 2 * margin));
    if (titleFS) {
      subFS = Math.min(subFS, Math.floor((titleFS * 3) / 4));
      headH += Math.floor(titleFS / 3);
    }
    headH += subFS;
  }
  if (rows.length && headH) headH += Math.floor(Math.max(titleFS, subFS) / 2);
  let fs = 0, rowH = 0;
  if (rows.length) {
    const longest = Math.max(...rows.map((x) => len(x.name) + len(x.value ?? "") + 3));
    rowH = (bottom - top - headH) / rows.length;
    fs = Math.min(Math.floor(rowH * 0.55), Math.floor((h * 7) / 100), fitWidth(longest, right - left));
    if (titleFS) fs = Math.min(fs, Math.floor((titleFS * 3) / 4));
    fs = Math.max(fs, 10);
    rowH = Math.min(rowH, fs * 2.2);
  }
  top += Math.trunc((bottom - top - headH - Math.trunc(rowH * rows.length)) / 2);
  const title = titleFS ? { y: top, fs: titleFS } : undefined;
  const subtitle = subFS ? { y: top + (titleFS ? titleFS + Math.floor(titleFS / 3) : 0), fs: subFS } : undefined;
  top += headH;
  return { left, right, footer, qr, title, subtitle, rows, fs, rowH, top };
}

function Preview({ board, bg, fonts }: { board: Board; bg?: Media; fonts: FontChoice[] }) {
  const b = resolved(board);
  const L = layout(b);
  const family = familyOf(fonts, b.font);
  const mid = (L.left + L.right) / 2;
  return (
    <svg className="board-preview" viewBox={`0 0 ${b.w} ${b.h}`} style={{ aspectRatio: `${b.w} / ${b.h}` }} fontFamily={family} fontWeight={700}>
      <rect width={b.w} height={b.h} fill={b.background} />
      {bg && <>
        <image href={`/api/media/${bg.id}/file?v=${bg.sha256.slice(0, 12)}`} width={b.w} height={b.h} preserveAspectRatio="xMidYMid slice" />
        <rect width={b.w} height={b.h} fill="#000" opacity={0.6} />
      </>}
      {L.title && <text x={b.w / 2} y={L.title.y + L.title.fs * 0.9} fontSize={L.title.fs} fill={b.title_color} textAnchor="middle">{b.title.trim()}</text>}
      {L.subtitle && <text x={b.w / 2} y={L.subtitle.y + L.subtitle.fs * 0.9} fontSize={L.subtitle.fs} fill={b.value_color} textAnchor="middle">{b.subtitle?.trim()}</text>}
      {L.rows.map((row, i) => {
        const rowTop = L.top + L.rowH * i;
        const base = rowTop + L.rowH / 2 + L.fs * 0.35;
        return (
          <g key={i}>
            {i > 0 && <rect x={L.left} y={rowTop} width={L.right - L.left} height={Math.max(1, Math.floor(L.fs / 20))} fill={b.value_color} opacity={0.3} />}
            <text x={L.left} y={base} fontSize={L.fs} fill={b.text_color}>{row.name.trim()}</text>
            <text x={L.right} y={base} fontSize={L.fs} fill={b.value_color} textAnchor="end">{row.value?.trim()}</text>
          </g>
        );
      })}
      {L.qr && <image href={`/api/qr?px=${L.qr.px}&text=${encodeURIComponent(b.qr!.trim())}`} x={L.qr.x} y={L.qr.y} width={L.qr.px} height={L.qr.px} />}
      {L.footer && <text x={mid} y={L.footer.y + L.footer.fs * 0.9} fontSize={L.footer.fs} fill={b.text_color} textAnchor="middle">{b.footer?.trim()}</text>}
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
  const { fonts } = useFonts(nodeId);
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
  // Where the rows come from: typed here, a table, or the weather forecast.
  const [src, setSrc] = useState<"rows" | "sheet" | "weather">("rows");
  const fromSheet = src === "sheet";
  const [sheetMsg, setSheetMsg] = useState("");
  const [query, setQuery] = useState("");
  const [places, setPlaces] = useState<Place[]>([]);
  const [reading, setReading] = useState(false);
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
        setB({ ...r.board, footer: r.board.footer ?? "", subtitle: r.board.subtitle ?? "", qr: r.board.qr ?? "" });
        setSrc(r.board.weather ? "weather" : r.board.sheet ? "sheet" : "rows");
        if (r.board.weather_error) setSheetMsg(t("Последното четене не успя: {error}. Екраните показват последната прочетена прогноза.", { error: serverText(r.board.weather_error) }));
        if (r.board.sheet_error) setSheetMsg(t("Последното четене не успя: {error}. Екраните показват последните прочетени редове.", { error: serverText(r.board.sheet_error) }));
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
  const empty = src === "weather" ? !b.weather : fromSheet ? !b.sheet?.trim() : !b.title.trim() && !rows.some((x) => x.name.trim() || x.value?.trim());

  /** Reads the table now so the preview shows its rows. */
  async function readSheet() {
    setReading(true);
    setSheetMsg("");
    try {
      const r = await api<{ rows: BoardRow[] }>("POST", "/api/media/sheet", { node_id: nodeId, sheet: b.sheet, header: !!b.sheet_header });
      set({ rows: r.rows });
      setSheetMsg(t("Прочетени редове: {n}", { n: r.rows.length }));
    } catch (e) {
      setSheetMsg(errorText(e));
    } finally {
      setReading(false);
    }
  }

  async function searchPlaces() {
    setReading(true);
    setSheetMsg("");
    try {
      const found = await api<Place[]>("GET", `/api/places?q=${encodeURIComponent(query.trim())}`);
      setPlaces(found);
      if (!found.length) setSheetMsg(t("Няма намерени места"));
    } catch (e) {
      setSheetMsg(errorText(e));
    } finally {
      setReading(false);
    }
  }

  /** Reads the forecast for wb so the preview shows it. */
  async function readWeather(wb: BoardWeather, newPlace: boolean) {
    setReading(true);
    setSheetMsg("");
    try {
      const r = await api<{ subtitle: string; rows: BoardRow[]; footer: string }>("POST", "/api/media/weather", { node_id: nodeId, weather: wb });
      setB((cur) => ({ ...cur, weather: wb, subtitle: r.subtitle, rows: r.rows, footer: r.footer,
        title: newPlace ? t("Времето в {place}", { place: wb.place }) : cur.title }));
      setPlaces([]);
    } catch (e) {
      setSheetMsg(errorText(e));
    } finally {
      setReading(false);
    }
  }

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const board = { ...b, rows: rows.filter((x) => x.name.trim() || x.value?.trim()), qr: b.qr?.trim() || undefined,
        sheet: fromSheet ? b.sheet?.trim() : undefined, sheet_header: fromSheet && b.sheet_header, sheet_error: undefined,
        weather: src === "weather" ? b.weather : undefined, weather_error: undefined };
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
              {src !== "weather" && <label>{t("Подзаглавие (по желание)")}<input value={b.subtitle ?? ""} maxLength={160} onChange={(e) => set({ subtitle: e.target.value })} /></label>}
              <h4>{t("Редове")}</h4>
              <div className="inline-form">
                <label className="radio"><input type="radio" checked={src === "rows"} onChange={() => { setSrc("rows"); setSheetMsg(""); }} /> {t("Пиша ги тук")}</label>
                <label className="radio"><input type="radio" checked={fromSheet}
                  onChange={() => { setSrc("sheet"); setSheetMsg(""); if (b.sheet_header === undefined) set({ sheet_header: true }); }} /> {t("От Google Таблица")}</label>
                <label className="radio"><input type="radio" checked={src === "weather"} onChange={() => { setSrc("weather"); setSheetMsg(""); }} /> {t("Прогноза за времето")}</label>
              </div>
              {src === "weather" && (
                <div className="board-sheet">
                  {b.weather && (
                    <div className="inline-form">
                      <span>📍 <strong>{b.weather.place}</strong></span>
                      <label className="radio">{t("Дни напред")}
                        <select value={b.weather.days} onChange={(e) => readWeather({ ...b.weather!, days: Number(e.target.value) }, false)}>
                          {[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n}</option>)}
                        </select>
                      </label>
                    </div>
                  )}
                  <form className="inline-form" onSubmit={(e) => { e.preventDefault(); if (query.trim()) searchPlaces(); }}>
                    <input value={query} maxLength={200} placeholder={b.weather ? t("Друго място…") : t("Град или село, напр. „Банско“")}
                      onChange={(e) => setQuery(e.target.value)} />
                    <button className="ghost" type="submit" disabled={reading || !query.trim()}>{reading ? t("Търсене…") : t("Търси")}</button>
                  </form>
                  {places.length > 0 && (
                    <ul className="place-list">
                      {places.map((p, i) => (
                        <li key={i}><button className="ghost" type="button" disabled={reading}
                          onClick={() => readWeather({ place: p.name, lat: p.lat, lon: p.lon, days: b.weather?.days ?? 3 }, true)}>
                          <strong>{p.name}</strong> <span className="muted small">{p.detail}</span>
                        </button></li>
                      ))}
                    </ul>
                  )}
                  {sheetMsg && <span className="small">{sheetMsg}</span>}
                  <p className="muted small">
                    {t("Подзаглавието показва времето сега, редовете — следващите дни. Хъбът обновява прогнозата на всеки 30 минути. Източник: MET Norway, посочен най-отдолу.")}
                  </p>
                </div>
              )}
              {fromSheet && (
                <div className="board-sheet">
                  <label>{t("Линк към таблицата")}
                    <input value={b.sheet ?? ""} maxLength={1000} placeholder="https://docs.google.com/spreadsheets/d/…"
                      onChange={(e) => set({ sheet: e.target.value })} />
                  </label>
                  <label className="check"><input type="checkbox" checked={!!b.sheet_header} onChange={(e) => set({ sheet_header: e.target.checked })} />
                    {" "}{t("Първият ред е с имената на колоните")}</label>
                  <div className="inline-form">
                    <button className="ghost" type="button" disabled={reading || !b.sheet?.trim()} onClick={readSheet}>
                      {reading ? t("Четене…") : t("Прочети таблицата")}
                    </button>
                    {sheetMsg && <span className="small">{sheetMsg}</span>}
                  </div>
                  <p className="muted small">
                    {t("Колона A е текстът, колона B — вдясно (цена, час). В Google Sheets: Споделяне → „Всеки с линка“ → Читател, после копирайте линка от адресната лента. Хъбът проверява таблицата на всеки 5 минути и обновява екраните сам.")}
                  </p>
                </div>
              )}
              {src === "rows" && <ol className="board-rows">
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
              </ol>}
              {src === "rows" && rows.length < MAX_ROWS && <button className="ghost" type="button" onClick={() => set({ rows: [...rows, { name: "", value: "" }] })}>+ {t("Ред")}</button>}
              <label>{t("Бележка отдолу (по желание)")}<input value={b.footer ?? ""} maxLength={160} onChange={(e) => set({ footer: e.target.value })} /></label>
              <label>{t("QR код (по желание): адрес, телефон или Wi-Fi")}
                <input value={b.qr ?? ""} maxLength={300} placeholder="https://…" onChange={(e) => set({ qr: e.target.value })} />
              </label>
              <label>{t("Отброяване до дата (по желание)")}
                <input type="date" value={b.count_to ?? ""} onChange={(e) => set({ count_to: e.target.value || undefined })} />
              </label>
              {b.count_to && (
                <p className="muted small">
                  {t("Напишете {дни} в заглавието или в ред, напр. „До Коледа остават {дни} дни“. Хъбът обновява таблото всяка нощ.")}
                </p>
              )}
            </div>

            <div className="ss-options">
              <Preview board={b} bg={bg} fonts={fonts} />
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
                <select value={b.font} onChange={(e) => set({ font: e.target.value })}>
                  {fonts.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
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
