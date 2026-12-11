import { useState, type FormEvent } from "react";
import { api, errorText, type Device, type TreeNode } from "./api";
import type { TreeIndex } from "./model";
import { t } from "./i18n";

const same = (a: string, b: string) => a.toLocaleLowerCase() === b.toLocaleLowerCase();

type TagUse = { tag: string; sites: TreeNode[]; devices: Device[] };

/** The labels used on the given sites and screens, each with what carries
 *  it, in the spelling met first. */
export function tagsOf(sites: TreeNode[], devices: Device[] = []): TagUse[] {
  const out: TagUse[] = [];
  const use = (tag: string) => {
    let e = out.find((x) => same(x.tag, tag));
    if (!e) out.push(e = { tag, sites: [], devices: [] });
    return e;
  };
  for (const s of sites) for (const tag of s.tags ?? []) use(tag).sites.push(s);
  for (const d of devices) for (const tag of d.tags ?? []) use(tag).devices.push(d);
  return out.sort((a, b) => a.tag.localeCompare(b.tag));
}

export function deviceHasTag(d: Device, tags: string[] | undefined): boolean {
  return !!tags?.length && (d.tags ?? []).some((a) => tags.some((b) => same(a, b)));
}

/** The labels a client already uses on its sites and screens, to offer. */
function knownTags(idx: TreeIndex, n: TreeNode, have: string[]): string[] {
  const client = idx.chain(n)[0];
  return tagsOf(idx.sitesUnder(client), idx.devicesUnder(client)).map((x) => x.tag).filter((x) => !have.some((y) => same(x, y)));
}

export function hasTag(n: TreeNode, tags: string[] | undefined): boolean {
  return n.kind === "site" && !!tags?.length && (n.tags ?? []).some((a) => tags.some((b) => same(a, b)));
}

/** A site's labels; its admins add and remove them. */
export function TagsCard({ node, idx, admin, onChange }: { node: TreeNode; idx: TreeIndex; admin: boolean; onChange: () => Promise<void> }) {
  return <TagsEditor id={`n${node.id}`} tags={node.tags ?? []} known={knownTags(idx, node, node.tags ?? [])} admin={admin}
    save={async (tags) => { await api("PUT", `/api/nodes/${node.id}/tags`, { tags }); await onChange(); }}
    hint={t("Кампания, насочена към етикет, се излъчва във всички обекти и екрани с него, в което и направление да са, включително в тези, които получат етикета по-късно.")} />;
}

/** A screen's labels ("Рецепция", "Тотем"); the admins of its site set them. */
export function DeviceTagsCard({ d, site, idx, admin, onChange }: { d: Device; site: TreeNode; idx: TreeIndex; admin: boolean; onChange: () => Promise<void> }) {
  return <TagsEditor id={`d${d.id}`} tags={d.tags ?? []} known={knownTags(idx, site, d.tags ?? [])} admin={admin}
    save={async (tags) => { await api("PATCH", `/api/devices/${d.id}`, { tags }); await onChange(); }}
    hint={t("Етикет на екрана събира еднаквите екрани от всички обекти: кампания с етикета „Рецепция“ върви на всички екрани с него, а не на целия обект.")} />;
}

function TagsEditor({ id, tags, known, admin, save: store, hint }: {
  id: string; tags: string[]; known: string[]; admin: boolean; save: (tags: string[]) => Promise<void>; hint: string;
}) {
  const [text, setText] = useState("");
  const [error, setError] = useState("");

  async function save(next: string[]) {
    setError("");
    try {
      await store(next);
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
          <input value={text} onChange={(e) => setText(e.target.value)} list={`tags-${id}`} maxLength={40} placeholder={t("напр. Мол")} />
          <datalist id={`tags-${id}`}>{known.map((x) => <option key={x} value={x} />)}</datalist>
          <button className="ghost">+ {t("Добави етикет")}</button>
          {error && <span className="error">{error}</span>}
        </form>
      )}
      <p className="muted small">{hint}</p>
    </div>
  );
}

/** The campaign's choice of labels among those on the sites and screens it can reach. */
export function TagPicker({ sites, devices, value, disabled, onChange }: {
  sites: TreeNode[]; devices: Device[]; value: string[] | undefined; disabled: boolean; onChange: (tags: string[] | undefined) => void;
}) {
  const all = tagsOf(sites, devices);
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
        {all.map(({ tag, sites, devices }) => {
          const on = picked.some((p) => same(p, tag));
          const where = [
            sites.length === 0 ? "" : sites.length === 1 ? t("1 обект") : t("{n} обекта", { n: sites.length }),
            devices.length === 0 ? "" : devices.length === 1 ? t("1 екран") : t("{n} екрана", { n: devices.length }),
          ].filter(Boolean).join(" · ");
          return (
            <label key={tag} className={"chip" + (on ? "" : " off")} title={[...sites.map((s) => s.name), ...devices.map((d) => "📺 " + d.name)].join(", ")}>
              <input type="checkbox" disabled={disabled} checked={on} onChange={() => toggle(tag)} />
              🏷 {tag} <span className="muted small">{where}</span>
            </label>
          );
        })}
        {gone.map((tag) => (
          <label key={tag} className="chip">
            <input type="checkbox" disabled={disabled} checked onChange={() => toggle(tag)} />
            🏷 {tag} <span className="muted small">{t("няма обекти и екрани")}</span>
          </label>
        ))}
      </div>
    </div>
  );
}
