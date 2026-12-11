import { useState, type FormEvent } from "react";
import { api, errorText, type TreeNode } from "./api";
import type { TreeIndex } from "./model";
import { t } from "./i18n";

const same = (a: string, b: string) => a.toLocaleLowerCase() === b.toLocaleLowerCase();

/** The labels used on the given sites, each with the sites carrying it,
 *  in the spelling met first. */
export function tagsOf(sites: TreeNode[]): { tag: string; sites: TreeNode[] }[] {
  const out: { tag: string; sites: TreeNode[] }[] = [];
  for (const s of sites) {
    for (const tag of s.tags ?? []) {
      const e = out.find((x) => same(x.tag, tag));
      if (e) e.sites.push(s);
      else out.push({ tag, sites: [s] });
    }
  }
  return out.sort((a, b) => a.tag.localeCompare(b.tag));
}

export function hasTag(n: TreeNode, tags: string[] | undefined): boolean {
  return n.kind === "site" && !!tags?.length && (n.tags ?? []).some((a) => tags.some((b) => same(a, b)));
}

/** A site's labels; its admins add and remove them. */
export function TagsCard({ node, idx, admin, onChange }: { node: TreeNode; idx: TreeIndex; admin: boolean; onChange: () => Promise<void> }) {
  const tags = node.tags ?? [];
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const client = idx.chain(node)[0];
  const known = tagsOf(idx.sitesUnder(client)).map((x) => x.tag).filter((x) => !tags.some((y) => same(x, y)));

  async function save(next: string[]) {
    setError("");
    try {
      await api("PUT", `/api/nodes/${node.id}/tags`, { tags: next });
      await onChange();
    } catch (err) {
      setError(errorText(err));
    }
  }
  function add(e: FormEvent) {
    e.preventDefault();
    const tag = text.trim();
    if (!tag) return;
    setText("");
    if (!tags.some((x) => same(x, tag))) save([...tags, tag]);
  }

  if (!admin && tags.length === 0) return null;
  return (
    <div className="card">
      <h3>{t("Етикети")}</h3>
      <div className="chips">
        {tags.length === 0 && <span className="muted small">{t("Няма етикети.")}</span>}
        {tags.map((tag) => (
          <span key={tag} className="chip">🏷 {tag}
            {admin && <button type="button" title={t("Махни етикета")} onClick={() => save(tags.filter((x) => x !== tag))}>×</button>}
          </span>
        ))}
      </div>
      {admin && (
        <form className="inline-form" onSubmit={add}>
          <input value={text} onChange={(e) => setText(e.target.value)} list={`tags-${node.id}`} maxLength={40} placeholder={t("напр. Мол")} />
          <datalist id={`tags-${node.id}`}>{known.map((x) => <option key={x} value={x} />)}</datalist>
          <button className="ghost">+ {t("Добави етикет")}</button>
          {error && <span className="error">{error}</span>}
        </form>
      )}
      <p className="muted small">{t("Кампания, насочена към етикет, се излъчва във всички обекти с него, в което и направление да са, включително в обектите, които получат етикета по-късно.")}</p>
    </div>
  );
}

/** The campaign's choice of labels among those on the sites it can reach. */
export function TagPicker({ sites, value, disabled, onChange }: {
  sites: TreeNode[]; value: string[] | undefined; disabled: boolean; onChange: (tags: string[] | undefined) => void;
}) {
  const all = tagsOf(sites);
  const picked = value ?? [];
  // A label kept in the campaign that no site carries any more still shows, so it can be removed.
  const gone = picked.filter((p) => !all.some((x) => same(x.tag, p)));
  if (all.length === 0 && gone.length === 0) return null;
  const toggle = (tag: string) => {
    const next = picked.some((p) => same(p, tag)) ? picked.filter((p) => !same(p, tag)) : [...picked, tag];
    onChange(next.length ? next : undefined);
  };
  return (
    <div className="tag-picker">
      <div className="small strong">{t("По етикет")}</div>
      <div className="chips">
        {all.map(({ tag, sites }) => {
          const on = picked.some((p) => same(p, tag));
          return (
            <label key={tag} className={"chip" + (on ? "" : " off")} title={sites.map((s) => s.name).join(", ")}>
              <input type="checkbox" disabled={disabled} checked={on} onChange={() => toggle(tag)} />
              🏷 {tag} <span className="muted small">{sites.length === 1 ? t("1 обект") : t("{n} обекта", { n: sites.length })}</span>
            </label>
          );
        })}
        {gone.map((tag) => (
          <label key={tag} className="chip">
            <input type="checkbox" disabled={disabled} checked onChange={() => toggle(tag)} />
            🏷 {tag} <span className="muted small">{t("няма обекти")}</span>
          </label>
        ))}
      </div>
    </div>
  );
}
