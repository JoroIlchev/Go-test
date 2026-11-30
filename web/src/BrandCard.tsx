import { useEffect, useState } from "react";
import { api, errorText, type Brand, type Media, type NodeBrand, type TreeNode } from "./api";
import { FONTS } from "./SlideshowDialog";
import { t } from "./i18n";

const MAX_COLORS = 5;

/** The client's logo, colours and font, offered first in the editors. */
export function BrandCard({ node }: { node: TreeNode }) {
  const [info, setInfo] = useState<NodeBrand | null>(null);
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");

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
          {b.font && <span className="muted">{FONTS.find((f) => f[0] === b.font)?.[1] ?? b.font}</span>}
        </div>
      ))}
      {editing && <BrandForm node={node} initial={b} canInherit={info.own} onSave={save} onCancel={() => setEditing(false)} />}
      {error && <div className="error">{error}</div>}
      <p className="muted small">
        {t("Важи за „{name}“ и всичко под него. При „Видео от снимки“ цветовете излизат първи, шрифтът е избран, а логото може да се сложи в ъгъла на видеото.", { name: node.name })}
      </p>
    </div>
  );
}

function BrandForm({ node, initial, canInherit, onSave, onCancel }: {
  node: TreeNode; initial: Brand; canInherit: boolean; onSave: (b: Brand | null) => void; onCancel: () => void;
}) {
  const [logo, setLogo] = useState(initial.logo_id ?? 0);
  const [colors, setColors] = useState(initial.colors);
  const [font, setFont] = useState<Brand["font"] | "">(initial.font ?? "");
  const [images, setImages] = useState<Media[]>([]);

  useEffect(() => {
    api<{ items: Media[] }>("GET", `/api/media?node_id=${node.id}`)
      .then((r) => setImages(r.items.filter((m) => m.kind === "image" && m.status === "ready"))).catch(() => {});
  }, [node.id]);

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
      <p className="muted small">{t("Качете логото в „Медия“ — най-добре PNG с прозрачен фон.")}</p>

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
        <select value={font} onChange={(e) => setFont(e.target.value as Brand["font"] | "")}>
          <option value="">{t("Без")}</option>
          {FONTS.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
        </select>
      </label>

      <div className="inline-form">
        <button className="primary" onClick={() => onSave({ logo_id: logo || undefined, colors, font: font || undefined })}>{t("Запази")}</button>
        {canInherit && <button className="ghost" onClick={() => onSave(null)}>{t("Наследи отгоре")}</button>}
        <button className="ghost" onClick={onCancel}>{t("Отказ")}</button>
      </div>
    </div>
  );
}
