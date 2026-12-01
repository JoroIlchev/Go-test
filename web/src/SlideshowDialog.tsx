import { useEffect, useState } from "react";
import {
  api, errorText, type Media, type NodeBrand, type SavedStyle, type Slide, type Slideshow, type SlideshowLogo, type SlideshowStyle, type TextStyle,
} from "./api";
import { formatDuration } from "./model";
import { locale, t } from "./i18n";

interface Props {
  nodeId: number;
  /** Media usable at the node: owned by it or by something above it. */
  library: Media[];
  initial?: Partial<Slideshow>;
  initialName?: string;
  /** When set, offers to put the finished video in place of the images. */
  replaceLabel?: string;
  onClose: () => void;
  onCreated: (m: Media, sh: Slideshow, replace: boolean) => void;
}

// Labels are Bulgarian keys, translated where shown.
const TRANSITIONS: [string, string][] = [
  ["fade", "Плавно преливане"],
  ["fadeblack", "През черно"],
  ["dissolve", "Разпадане"],
  ["smoothleft", "Меко плъзгане"],
  ["slideleft", "Плъзгане"],
  ["wipeleft", "Завеса"],
  ["circleopen", "Кръг"],
  ["zoomin", "Приближаване"],
  ["none", "Без преход (рязко)"],
];
const DEFAULT_S = 5;

export const FONTS: [TextStyle["font"], string, string][] = [
  ["arial", "Arial", "Arial, sans-serif"],
  ["segoe", "Segoe UI", "'Segoe UI', sans-serif"],
  ["impact", "Impact (реклами)", "Impact, sans-serif"],
  ["verdana", "Verdana", "Verdana, sans-serif"],
  ["georgia", "Georgia", "Georgia, serif"],
  ["comic", "Comic Sans", "'Comic Sans MS', cursive"],
];
// The preview repeats the animation so it can be seen without rendering.
const ANIMS: [string, string][] = [["", "Веднага, без анимация"], ["fade", "Плавно изсветляване"], ["rise", "Изплува отдолу"], ["slide", "Влиза отляво"]];
const SIZES: [TextStyle["size"], string, number][] = [["s", "Малък", 0.045], ["m", "Среден", 0.065], ["l", "Голям", 0.09], ["xl", "Огромен", 0.12]];
const COLORS = ["#ffffff", "#ffcc00", "#ff3b30", "#34c759", "#000000"];
const POSITIONS: [NonNullable<Slide["text_pos"]>, string][] = [["top", "Горе"], ["center", "В средата"], ["bottom", "Долу"]];
const CORNERS: [SlideshowLogo["corner"], string][] = [["tl", "Горе вляво"], ["tr", "Горе вдясно"], ["bl", "Долу вляво"], ["br", "Долу вдясно"]];
const LOGO_SIZES: [SlideshowLogo["size"], string, number][] = [["s", "Малко", 0.12], ["m", "Средно", 0.18], ["l", "Голямо", 0.26]];
const QR_SIZES: [SlideshowLogo["size"], string, number][] = [["s", "Малко", 0.2], ["m", "Средно", 0.28], ["l", "Голямо", 0.36]];

// Ready-made looks; names are Bulgarian keys, translated where shown.
const BUILTIN_STYLES: [string, SlideshowStyle][] = [
  ["Промо – динамично", { transition: "slideleft", transition_s: 0.5, motion: true, background: "blur", portrait: false, repeat_to_s: 60,
    text_style: { font: "impact", size: "xl", color: "#ffcc00", box: "none", anim: "slide" } }],
  ["Спокойно и елегантно", { transition: "fade", transition_s: 1.5, motion: true, background: "blur", portrait: false, repeat_to_s: 60,
    text_style: { font: "georgia", size: "m", color: "#ffffff", box: "dark", anim: "fade" } }],
  ["Фитнес – енергично", { transition: "zoomin", transition_s: 0.5, motion: true, background: "crop", portrait: false, repeat_to_s: 60,
    text_style: { font: "impact", size: "l", color: "#ffffff", box: "none", anim: "rise" } }],
  ["Меню и цени", { transition: "fadeblack", transition_s: 1, motion: false, background: "black", portrait: false, repeat_to_s: 60,
    text_style: { font: "arial", size: "l", color: "#ffffff", box: "dark" } }],
  ["Само снимките, без ефекти", { transition: "none", transition_s: 0, motion: false, background: "blur", portrait: false, repeat_to_s: 60,
    text_style: { font: "arial", size: "m", color: "#ffffff", box: "dark" } }],
];

export function SlideshowDialog({ nodeId, library, initial, initialName, replaceLabel, onClose, onCreated }: Props) {
  const images = library.filter((m) => m.kind === "image" && m.status === "ready");
  const audios = library.filter((m) => m.kind === "audio" && m.status === "ready");
  const byId = new Map(library.map((m) => [m.id, m]));
  const [name, setName] = useState(initialName ?? t("Слайдшоу"));
  const [sh, setSh] = useState<Slideshow>({
    items: [], transition: "fade", transition_s: 1, motion: true, background: "blur", portrait: false, repeat_to_s: 60,
    text_style: { font: "arial", size: "m", color: "#ffffff", box: "dark" }, ...initial,
  });
  const [brand, setBrand] = useState<NodeBrand | null>(null);
  const [styles, setStyles] = useState<SavedStyle[]>([]);
  const [styleKey, setStyleKey] = useState("");
  const [sel, setSel] = useState(0);
  const [replace, setReplace] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const set = (p: Partial<Slideshow>) => setSh({ ...sh, ...p });
  const setStyle = (p: Partial<TextStyle>) => set({ text_style: { ...sh.text_style, ...p } });
  const items = sh.items;
  const setItem = (i: number, p: Partial<Slide>) => set({ items: items.map((x, j) => (j === i ? { ...x, ...p } : x)) });

  useEffect(() => {
    api<NodeBrand>("GET", `/api/nodes/${nodeId}/brand`).then((b) => {
      setBrand(b);
      // A new video starts in the brand's font.
      if (b.brand.font && !initial?.text_style) setSh((cur) => ({ ...cur, text_style: { ...cur.text_style, font: b.brand.font! } }));
    }).catch(() => {});
    api<SavedStyle[]>("GET", `/api/styles?node_id=${nodeId}`).then(setStyles).catch(() => {});
  }, [nodeId]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
  return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  function move(from: number, to: number) {
    const next = [...items];
    const [it] = next.splice(from, 1);
    next.splice(to, 0, it);
    set({ items: next });
  }

  /** Takes over a style's look; the pictures and their texts stay. */
  function applyStyle(key: string) {
    setStyleKey(key);
    const st = key.startsWith("b:") ? BUILTIN_STYLES[Number(key.slice(2))]?.[1] : styles.find((s) => `s:${s.id}` === key)?.style;
    if (!st) return;
    const font = key.startsWith("b:") && brand?.brand.font ? brand.brand.font : st.text_style.font;
    const logoId = brand?.logo?.id;
    setSh({
      ...sh, transition: st.transition, transition_s: st.transition_s, motion: st.motion, background: st.background,
      portrait: st.portrait, repeat_to_s: st.repeat_to_s, text_style: { ...st.text_style, font },
      logo: st.logo_corner && logoId ? { media_id: logoId, corner: st.logo_corner, size: st.logo_size ?? "m" } : key.startsWith("s:") ? undefined : sh.logo,
    });
  }

  async function saveStyle() {
    const name = prompt(t("Име на стила (напр. „Есенна промоция“):"))?.trim();
    if (!name) return;
    setError("");
    const style: SlideshowStyle = {
      transition: sh.transition, transition_s: sh.transition === "none" ? 0 : sh.transition_s, motion: sh.motion, background: sh.background,
      portrait: sh.portrait, text_style: sh.text_style, repeat_to_s: sh.repeat_to_s, logo_corner: sh.logo?.corner, logo_size: sh.logo?.size,
    };
    try {
      const saved = await api<SavedStyle>("POST", "/api/styles", { node_id: nodeId, name, style });
      setStyles([...styles, saved].sort((a, b) => a.name.localeCompare(b.name, locale())));
      setStyleKey(`s:${saved.id}`);
    } catch (e) {
      setError(errorText(e));
    }
  }

  async function deleteStyle(s: SavedStyle) {
    if (!confirm(t("Да изтрия ли стила „{name}“?", { name: s.name }))) return;
    try {
      await api("DELETE", `/api/styles/${s.id}`);
      setStyles(styles.filter((x) => x.id !== s.id));
      setStyleKey("");
    } catch (e) {
      setError(errorText(e));
    }
  }

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const body = { ...sh, transition_s: sh.transition === "none" ? 0 : sh.transition_s };
      const m = await api<Media>("POST", "/api/media/render", { node_id: nodeId, name, slideshow: body });
      onCreated(m, body, replace);
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  }

  const total = items.reduce((s, it) => s + it.duration_s, 0);
  const tooShort = sh.transition !== "none" && items.length > 1 && items.some((it) => it.duration_s <= sh.transition_s);
  const cur = Math.min(sel, items.length - 1);
  const repeats = sh.repeat_to_s && total > 0 && sh.repeat_to_s > total ? Math.ceil(sh.repeat_to_s / total) : 1;
  const shown = cur >= 0 ? items[cur] : undefined;
  const first = shown ? byId.get(shown.media_id) : undefined;
  const st = sh.text_style;
  const hasText = items.some((it) => it.text?.trim());
  const brandColors = brand?.brand.colors ?? [];
  const colors = [...brandColors, ...COLORS.filter((c) => !brandColors.includes(c))];
  const brandLogo = brand?.logo ?? null;
  const logo = sh.logo;
  const setLogo = (p: Partial<SlideshowLogo>) => logo && set({ logo: { ...logo, ...p } });
  const qr = sh.qr;
  const setQR = (p: Partial<NonNullable<Slideshow["qr"]>>) => qr && set({ qr: { ...qr, ...p } });

  return (
    <div className="modal-back" onClick={onClose}>
      <div className="modal wide" onClick={(e) => e.stopPropagation()}>
        <div className="title-row">
          <h3>🎬 {t("Направи видео от снимки")}</h3>
          <span className="spacer" />
          <button className="ghost" onClick={onClose}>{t("Затвори")}</button>
        </div>

        <div className="ss-grid">
          <div>
            <label>{t("Име на видеото")}<input value={name} onChange={(e) => setName(e.target.value)} /></label>
            <h4>{t("Снимки по ред")}</h4>
            {items.length === 0 ? <div className="empty-playlist">{t("Натиснете снимки отдолу, за да ги добавите.")}</div> : (
              <ol className="playlist">
                {items.map((it, i) => {
                  const m = byId.get(it.media_id);
                  return (
                    <li key={i} className={"slide-row" + (i === cur ? " current" : "")} onClick={() => setSel(i)}>
                      <span className="pl-num">{i + 1}</span>
                      <span className="pl-thumb">{m?.has_thumb && <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" />}</span>
                      <span className="pl-name">{m?.name ?? `#${it.media_id}`}</span>
                      <label className="dur">
                        <input type="number" min={1} max={120} value={it.duration_s}
                          onChange={(e) => setItem(i, { duration_s: Number(e.target.value) })} /> {t("сек")}
                      </label>
                      <span className="pl-actions">
                        <button className="ghost icon" disabled={i === 0} onClick={() => move(i, i - 1)} aria-label={t("Нагоре")}>↑</button>
                        <button className="ghost icon" disabled={i === items.length - 1} onClick={() => move(i, i + 1)} aria-label={t("Надолу")}>↓</button>
                        <button className="ghost icon danger" onClick={(e) => { e.stopPropagation(); set({ items: items.filter((_, j) => j !== i) }); }} aria-label={t("Махни")}>✕</button>
                      </span>
                      <div className="slide-text">
                        <textarea rows={it.text?.includes("\n") ? 2 : 1} maxLength={300} value={it.text ?? ""} placeholder={t("Текст върху снимката (по желание)")}
                          onFocus={() => setSel(i)} onChange={(e) => setItem(i, { text: e.target.value })} />
                        {it.text?.trim() && (
                          <select value={it.text_pos ?? "bottom"} onChange={(e) => setItem(i, { text_pos: e.target.value as Slide["text_pos"] })}>
                            {POSITIONS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                          </select>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ol>
            )}
            <div className="picker-grid small-picks">
              {images.map((m) => (
                <button key={m.id} className="pick" title={m.name}
                  onClick={() => { set({ items: [...items, { media_id: m.id, duration_s: DEFAULT_S }] }); setSel(items.length); }}>
                  {m.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" loading="lazy" /> : <span className="thumb-icon">🖼</span>}
                  <span className="pick-name">{m.name}</span>
                </button>
              ))}
              {images.length === 0 && <p className="muted small">{t("Няма готови снимки. Качете ги от раздел „Медия“.")}</p>}
            </div>
          </div>

          <div className="ss-options">
            <div className="style-bar">
              <label>{t("Стил")}
                <select value={styleKey} onChange={(e) => applyStyle(e.target.value)}>
                  <option value="">{t("— изберете готов стил —")}</option>
                  <optgroup label={t("Готови")}>
                    {BUILTIN_STYLES.map(([n], i) => <option key={n} value={`b:${i}`}>{t(n)}</option>)}
                  </optgroup>
                  {styles.length > 0 && (
                    <optgroup label={t("Запазени")}>
                      {styles.map((s) => <option key={s.id} value={`s:${s.id}`}>{s.name} · {s.owner_name}</option>)}
                    </optgroup>
                  )}
                </select>
              </label>
              <button className="ghost" type="button" onClick={saveStyle} title={t("Запазва прехода, движението, текста и логото, без снимките")}>
                {t("Запази като стил")}
              </button>
              {(() => {
                const s = styles.find((x) => `s:${x.id}` === styleKey);
                return s?.can_delete && <button className="ghost danger" type="button" onClick={() => deleteStyle(s)}>{t("Изтрий стила")}</button>;
              })()}
            </div>
            <div className={"ss-preview" + (sh.portrait ? " portrait" : "")}>
              {first && <>
                {sh.background === "blur" && <img className="bg" src={`/api/media/${first.id}/file`} alt="" />}
                <img className={"fg " + sh.background} src={`/api/media/${first.id}/file`} alt="" />
              </>}
              {shown?.text?.trim() && (
                <div key={`${cur}-${st.anim ?? ""}`} className={`ss-caption pos-${shown.text_pos ?? "bottom"} box-${st.box}${st.anim ? " anim-" + st.anim : ""}`} style={{
                  color: st.color,
                  fontFamily: FONTS.find((f) => f[0] === st.font)?.[2] ?? "sans-serif",
                  fontSize: `calc(${SIZES.find((x) => x[0] === st.size)?.[2] ?? 0.065} * 100cqmin)`,
                }}>{shown.text.trim()}</div>
              )}
              {qr?.text.trim() && (
                <img className={`ss-logo corner-${qr.corner}`} src={`/api/qr?px=256&text=${encodeURIComponent(qr.text.trim())}`} alt=""
                  style={{ width: `calc(${QR_SIZES.find((x) => x[0] === qr.size)?.[2] ?? 0.28} * 100cqmin)` }} />
              )}
              {logo && (
                <img className={`ss-logo corner-${logo.corner}`} src={`/api/media/${logo.media_id}/file`} alt=""
                  style={{ width: `calc(${LOGO_SIZES.find((x) => x[0] === logo.size)?.[2] ?? 0.18} * 100cqmin)` }} />
              )}
            </div>
            {items.length > 1 && <span className="muted small">{t("Показана е снимка {n}. Натиснете друга в списъка, за да я видите.", { n: cur + 1 })}</span>}

            {hasText && (
              <fieldset>
                <legend>{t("Текст")}</legend>
                <div className="grid2">
                  <label>{t("Шрифт")}
                    <select value={st.font} onChange={(e) => setStyle({ font: e.target.value as TextStyle["font"] })}>
                      {FONTS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                    </select>
                  </label>
                  <label>{t("Размер")}
                    <select value={st.size} onChange={(e) => setStyle({ size: e.target.value as TextStyle["size"] })}>
                      {SIZES.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                    </select>
                  </label>
                </div>
                <div className="swatches">
                  <span className="small">{t("Цвят")}</span>
                  {colors.map((c) => (
                    <button key={c} type="button" className={"swatch" + (st.color.toLowerCase() === c ? " on" : "")}
                      style={{ background: c }} onClick={() => setStyle({ color: c })} aria-label={c} />
                  ))}
                  <input type="color" value={st.color} onChange={(e) => setStyle({ color: e.target.value })} title={t("Друг цвят")} />
                </div>
                <label className="radio"><input type="radio" checked={st.box === "dark"} onChange={() => setStyle({ box: "dark" })} /> {t("Върху тъмна лента")}</label>
                <label className="radio"><input type="radio" checked={st.box === "light"} onChange={() => setStyle({ box: "light" })} /> {t("Върху светла лента")}</label>
                <label className="radio"><input type="radio" checked={st.box === "none"} onChange={() => setStyle({ box: "none" })} /> {t("Без лента, с контур")}</label>
                <label>{t("Появяване на текста")}
                  <select value={st.anim ?? ""} onChange={(e) => setStyle({ anim: (e.target.value || undefined) as TextStyle["anim"] })}>
                    {ANIMS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                  </select>
                </label>
              </fieldset>
            )}

            {(brandLogo || logo) && (
              <fieldset>
                <legend>{t("Лого")}</legend>
                <label className="check">
                  <input type="checkbox" checked={!!logo}
                    onChange={(e) => set({ logo: e.target.checked && brandLogo ? { media_id: brandLogo.id, corner: "tr", size: "m" } : undefined })} />
                  {t("Логото на клиента в ъгъла")}
                </label>
                {logo && (
                  <div className="grid2">
                    <label>{t("Ъгъл")}
                      <select value={logo.corner} onChange={(e) => setLogo({ corner: e.target.value as SlideshowLogo["corner"] })}>
                        {CORNERS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                      </select>
                    </label>
                    <label>{t("Размер")}
                      <select value={logo.size} onChange={(e) => setLogo({ size: e.target.value as SlideshowLogo["size"] })}>
                        {LOGO_SIZES.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                      </select>
                    </label>
                  </div>
                )}
              </fieldset>
            )}

            <fieldset>
              <legend>{t("QR код")}</legend>
              <label className="check">
                <input type="checkbox" checked={!!qr} onChange={(e) => set({ qr: e.target.checked ? { text: "", corner: "br", size: "m" } : undefined })} />
                {t("QR код в ъгъла (сайт, меню, отзиви, Wi-Fi)")}
              </label>
              {qr && (
                <>
                  <input value={qr.text} maxLength={300} placeholder="https://…" onChange={(e) => setQR({ text: e.target.value })} />
                  <div className="grid2">
                    <label>{t("Ъгъл")}
                      <select value={qr.corner} onChange={(e) => setQR({ corner: e.target.value as SlideshowLogo["corner"] })}>
                        {CORNERS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                      </select>
                    </label>
                    <label>{t("Размер")}
                      <select value={qr.size} onChange={(e) => setQR({ size: e.target.value as SlideshowLogo["size"] })}>
                        {QR_SIZES.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
                      </select>
                    </label>
                  </div>
                </>
              )}
            </fieldset>

            <label>{t("Преход между снимките")}
              <select value={sh.transition} onChange={(e) => set({ transition: e.target.value })}>
                {TRANSITIONS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
              </select>
            </label>
            {sh.transition !== "none" && (
              <label>{t("Продължителност на прехода")}
                <select value={sh.transition_s} onChange={(e) => set({ transition_s: Number(e.target.value) })}>
                  {[0.5, 1, 1.5, 2].map((s) => <option key={s} value={s}>{s.toLocaleString(locale())} {t("сек")}</option>)}
                </select>
              </label>
            )}
            <label className="check">
              <input type="checkbox" checked={sh.motion} onChange={(e) => set({ motion: e.target.checked })} />
              {t("Бавно приближаване и отдалечаване (оживява снимките)")}
            </label>

            <fieldset>
              <legend>{t("Когато снимката не е с формата на екрана")}</legend>
              <label className="radio"><input type="radio" checked={sh.background === "blur"} onChange={() => set({ background: "blur" })} />
                {t("Цялата снимка, отстрани размазано копие")}</label>
              <label className="radio"><input type="radio" checked={sh.background === "black"} onChange={() => set({ background: "black" })} />
                {t("Цялата снимка, черни ленти")}</label>
              <label className="radio"><input type="radio" checked={sh.background === "crop"} onChange={() => set({ background: "crop" })} />
                {t("Запълва екрана, изрязва краищата")}</label>
            </fieldset>

            <fieldset>
              <legend>{t("Екран")}</legend>
              <label className="radio"><input type="radio" checked={!sh.portrait} onChange={() => set({ portrait: false })} />
                {t("Хоризонтален (1920×1080)")}</label>
              <label className="radio"><input type="radio" checked={sh.portrait} onChange={() => set({ portrait: true })} />
                {t("Вертикален (1080×1920)")}</label>
            </fieldset>

            <label>{t("Музика")}
              <select value={sh.audio_id ?? 0} onChange={(e) => set({ audio_id: Number(e.target.value) || undefined })}>
                <option value={0}>{t("Без музика")}</option>
                {audios.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </select>
            </label>

            <label>{t("Повтори снимките във видеото, докато стане поне")}
              <select value={sh.repeat_to_s ?? 0} onChange={(e) => set({ repeat_to_s: Number(e.target.value) || undefined })}>
                <option value={0}>{t("Без повторение")}</option>
                {[60, 120, 300, 600].map((s) => <option key={s} value={s}>{t("{n} мин", { n: s / 60 })}</option>)}
              </select>
            </label>
            <p className="muted small">
              {t("Кратък клип, който плейърът пуска отначало пак и пак, мига в черно при всяко повторение и на някои устройства натоварва паметта. По-дългият файл се върти гладко.")}
            </p>
          </div>
        </div>

        {error && <div className="error">{error}</div>}
        {tooShort && <div className="notice small">{t("Всяка снимка трябва да стои по-дълго от прехода ({s} сек).", { s: sh.transition_s.toLocaleString(locale()) })}</div>}
        <div className="title-row">
          <span className="muted">{t("Дължина:")} <strong>{formatDuration(total * 1000)}</strong>{items.length > 0 && ` · ${t("{n} снимки", { n: items.length })}`}
            {repeats > 1 && <> · {t("повторено {n}× =", { n: repeats })} <strong>{formatDuration(total * repeats * 1000)}</strong></>}</span>
          <span className="spacer" />
          {replaceLabel && (
            <label className="check small"><input type="checkbox" checked={replace} onChange={(e) => setReplace(e.target.checked)} /> {replaceLabel}</label>
          )}
          <button className="primary" disabled={busy || items.length === 0 || tooShort || (!!qr && !qr.text.trim())} onClick={submit}>
            {busy ? t("Изпращане…") : t("Направи видео")}
          </button>
        </div>
        <p className="muted small">{t("Видеото се прави на сървъра (обикновено под минута) и се появява в библиотеката като ново видео. Снимките остават непроменени.")}</p>
      </div>
    </div>
  );
}
