import { useEffect, useState } from "react";
import { api, ApiError, errorText, uploadFile, type Brand, type Media, type NodeBrand, type TreeNode } from "./api";
import { familyOf, useFonts } from "./fonts";
import { t } from "./i18n";

const MAX_COLORS = 5;

/** The client's logo, colours and font, offered first in the editors. */
export function BrandCard({ node }: { node: TreeNode }) {
  const [info, setInfo] = useState<NodeBrand | null>(null);
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");
  const { fonts, reload: reloadFonts } = useFonts(node.id);

  useEffect(() => {
    setEditing(false);
    api<NodeBrand>("GET", `/api/nodes/${node.id}/brand`).then(setInfo).catch((e) => setError(errorText(e)));
  }, [node.id]);

  if (!info) return error ? <div className="error">{error}</div> : null;
  const b = info.brand;
  const empty = !b.logo_id && b.colors.length === 0 && !b.font;
  if (empty && !info.can_edit) return null;

  async function save(brand: Brand | null) {
    setError("");
    try {
      setInfo(await api<NodeBrand>("PUT", `/api/nodes/${node.id}/brand`, { brand }));
      setEditing(false);
    } catch (e) {
      setError(errorText(e));
    }
  }

  const source = info.own ? t("зададено тук") : info.from_node_id ? t("наследено от „{name}“", { name: info.from_name ?? "" }) : "";
  return (
    <div className="card">
      <div className="title-row">
        <h3>{t("Бранд")}</h3>
        {source && <span className="muted small">({source})</span>}
        <span className="spacer" />
        {info.can_edit && !editing && <button className="ghost" onClick={() => setEditing(true)}>{t("Промени")}</button>}
      </div>
      {!editing && (empty ? <p className="muted">{t("Няма зададен бранд.")}</p> : (
        <div className="brand-view">
          {info.logo?.has_thumb && <img className="brand-logo" src={`/api/media/${info.logo.id}/thumb`} alt={t("Лого")} />}
          {b.colors.map((c) => <span key={c} className="swatch static" style={{ background: c }} title={c} />)}
          {b.font && <span className="muted" style={{ fontFamily: familyOf(fonts, b.font) }}>{fonts.find((f) => f[0] === b.font)?.[1] ?? b.font}</span>}
        </div>
      ))}
      {editing && <BrandForm node={node} initial={b} canInherit={info.own} fonts={fonts} onFontAdded={reloadFonts}
        onSave={save} onCancel={() => setEditing(false)} />}
      {error && <div className="error">{error}</div>}
      <p className="muted small">
        {t("Важи за „{name}“ и всичко под него. При „Видео от снимки“ цветовете излизат първи, шрифтът е избран, а логото може да се сложи в ъгъла на видеото.", { name: node.name })}
      </p>
    </div>
  );
}

function BrandForm({ node, initial, canInherit, fonts, onFontAdded, onSave, onCancel }: {
  node: TreeNode; initial: Brand; canInherit: boolean; fonts: [string, string, string][]; onFontAdded: () => void;
  onSave: (b: Brand | null) => void; onCancel: () => void;
}) {
  const [logo, setLogo] = useState(initial.logo_id ?? 0);
  const [colors, setColors] = useState(initial.colors);
  const [font, setFont] = useState(initial.font ?? "");
  const [images, setImages] = useState<Media[]>([]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  const loadImages = () => api<{ items: Media[] }>("GET", `/api/media?node_id=${node.id}`)
    .then((r) => {
      const ready = r.items.filter((m) => m.kind === "image" && m.status === "ready");
      // PNG first: a logo is best with a see-through background.
      setImages([...ready.filter((m) => m.ext === "png"), ...ready.filter((m) => m.ext !== "png")]);
      return r.items;
    });
  useEffect(() => { loadImages().catch(() => {}); }, [node.id]); // eslint-disable-line react-hooks/exhaustive-deps

  // The logo goes into the node's media like any picture, and is picked once processed.
  async function uploadLogo(f: File) {
    setBusy(t("Качване на логото…"));
    setError("");
    try {
      const res = await uploadFile(node.id, f, () => {}, { image_screen: "off", image_quality: "high", video_auto: "problems", video_max: 1080, video_quality: "normal" });
      if (res.error || !res.media) throw new ApiError(400, res.error ?? "upload failed");
      for (let i = 0; i < 60; i++) {
        const items = await loadImages();
        const m = items.find((x) => x.id === res.media!.id);
        if (m?.status === "ready") { setLogo(m.id); break; }
        if (m?.status === "failed") throw new ApiError(400, m.error);
        await new Promise((r) => setTimeout(r, 1000));
      }
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy("");
    }
  }

  async function uploadFont(f: File) {
    setBusy(t("Качване на шрифта…"));
    setError("");
    try {
      const fd = new FormData();
      fd.append("file", f, f.name);
      const resp = await fetch(`/api/nodes/${node.id}/fonts`, { method: "POST", headers: { "X-Marquee": "1" }, body: fd });
      const out = await resp.json();
      if (!resp.ok) throw new ApiError(resp.status, out.error ?? resp.statusText);
      onFontAdded();
      setFont(out.key);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy("");
    }
  }

  return (
    <div className="brand-form">
      <h4>{t("Лого")}</h4>
      <div className="picker-grid small-picks">
        <button className={"pick" + (logo === 0 ? " on" : "")} onClick={() => setLogo(0)}>
          <span className="thumb-icon">∅</span><span className="pick-name">{t("Без лого")}</span>
        </button>
        {images.map((m) => (
          <button key={m.id} className={"pick" + (logo === m.id ? " on" : "")} title={m.name} onClick={() => setLogo(m.id)}>
            {m.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" loading="lazy" /> : <span className="thumb-icon">🖼</span>}
            <span className="pick-name">{m.name}</span>
          </button>
        ))}
      </div>
      <label className="ghost btn-link file-link">
        {t("Качи лого")}
        <input type="file" accept="image/png,image/jpeg,image/webp" hidden
          onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ""; if (f) uploadLogo(f); }} />
      </label>
      <p className="muted small">{t("Най-добре PNG с прозрачен фон; качва се в „Медия“ на „{name}“ без смаляване. PNG файловете са първи.", { name: node.name })}</p>

      <h4>{t("Фирмени цветове")}</h4>
      <div className="swatches">
        {colors.map((c, i) => (
          <span key={i} className="brand-color">
            <input type="color" value={c} onChange={(e) => setColors(colors.map((x, j) => (j === i ? e.target.value : x)))} />
            <button className="ghost icon danger" onClick={() => setColors(colors.filter((_, j) => j !== i))} aria-label={t("Махни")}>✕</button>
          </span>
        ))}
        {colors.length < MAX_COLORS && <button className="ghost" onClick={() => setColors([...colors, "#ffffff"])}>+ {t("Цвят")}</button>}
      </div>

      <label>{t("Фирмен шрифт")}
        <select value={font} onChange={(e) => setFont(e.target.value)} style={{ fontFamily: font ? familyOf(fonts, font) : undefined }}>
          <option value="">{t("Без")}</option>
          {fonts.map(([v, l, family]) => <option key={v} value={v} style={{ fontFamily: family }}>{t(l)}</option>)}
        </select>
      </label>
      <label className="ghost btn-link file-link">
        {t("Качи шрифт (TTF или OTF)")}
        <input type="file" accept=".ttf,.otf" hidden onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ""; if (f) uploadFont(f); }} />
      </label>
      {font && <p className="brand-font-sample" style={{ fontFamily: familyOf(fonts, font) }}>{t("Пролетна промоция −20%")}</p>}
      {busy && <p className="muted small">{busy}</p>}
      {error && <div className="error">{error}</div>}

      <div className="inline-form">
        <button className="primary" onClick={() => onSave({ logo_id: logo || undefined, colors, font: font || undefined })}>{t("Запази")}</button>
        {canInherit && <button className="ghost" onClick={() => onSave(null)}>{t("Наследи отгоре")}</button>}
        <button className="ghost" onClick={onCancel}>{t("Отказ")}</button>
      </div>
    </div>
  );
}
