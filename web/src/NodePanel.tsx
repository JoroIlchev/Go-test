import { useState, type FormEvent } from "react";
import { api, errorText, type Device, type DeviceContent, type Kind, type TreeNode, type User } from "./api";
import { ago, deviceState, isAdminOf, kindLabel, type TreeIndex, isStaff } from "./model";
import type { Selection } from "./App";
import { UsersSection } from "./UsersSection";
import { TagsCard } from "./SiteTags";
import { MediaLibrary } from "./MediaLibrary";
import { CampaignList } from "./CampaignList";
import { CalendarView } from "./Calendar";
import { JournalCard } from "./Journal";
import { PollCard } from "./PollCard";
import { BrandCard } from "./BrandCard";
import { EmergencyCard } from "./EmergencyCard";
import { PlanCard } from "./PlanCard";
import { UpdatesCard } from "./UpdatesCard";
import { ContentSummary, useNodeContent } from "./DeviceContent";
import { t } from "./i18n";

interface Props {
  me: User;
  idx: TreeIndex;
  node: TreeNode;
  serverTime: string;
  onChange: () => Promise<void>;
  onSelect: (s: Selection) => void;
}

export function NodePanel({ me, idx, node, serverTime, onChange, onSelect }: Props) {
  const admin = isAdminOf(me, node, idx);
  const staff = isStaff(me);
  const plan = idx.plan(node);
  // The client's plan binds its own admins, never the operator's people.
  const grows = staff || plan.self_tree;
  const sitesFull = !staff && plan.max_sites > 0 && plan.sites >= plan.max_sites;
  const parent = node.parent_id !== null ? idx.byId.get(node.parent_id) : undefined;
  const canDelete = me.is_super || (grows && parent !== undefined && isAdminOf(me, parent, idx));
  const children = idx.children.get(node.id) ?? [];
  const devices = idx.devicesUnder(node);
  const content = useNodeContent(node.id, serverTime);
  const [error, setError] = useState("");
  const [tab, setTab] = useState<"overview" | "campaigns" | "calendar" | "media">(node.house ? "campaigns" : "overview");
  const [moving, setMoving] = useState(false);
  // Moving takes it from its parent and adds it elsewhere: both need an admin.
  const canMove = !node.house && node.kind !== "client" && grows && parent !== undefined && isAdminOf(me, parent, idx);

  if (node.house) {
    return (
      <section>
        <div className="title-row"><h2>★ {t("Моята реклама")}</h2></div>
        <p className="muted">
          {t("Вашите реклами, които се въртят на екраните на клиентите: всяка кампания тук се пуска определен брой пъти на ден, разпределени равномерно в часовете, в които екранът показва съдържание. Екран без собствени кампании на клиента върти рекламите ви непрекъснато, докато клиентът не добави своя. Клиентите не виждат този раздел и не могат да променят рекламите.")}
        </p>
        <div className="tabs">
          <button className={tab === "campaigns" ? "on" : ""} onClick={() => setTab("campaigns")}>{t("Кампании")}</button>
          <button className={tab === "media" ? "on" : ""} onClick={() => setTab("media")}>{t("Медия")}</button>
        </div>
        {tab === "campaigns" && <CampaignList me={me} idx={idx} node={node} onSelect={onSelect} />}
        {tab === "media" && <MediaLibrary me={me} idx={idx} node={node} />}
      </section>
    );
  }

  async function rename() {
    const name = prompt(t("Ново име"), node.name);
    if (!name || name === node.name) return;
    try {
      await api("PATCH", `/api/nodes/${node.id}`, { name });
      await onChange();
    } catch (e) {
      setError(errorText(e));
    }
  }

  async function remove() {
    if (!confirm(t("Да изтрия ли „{name}“?", { name: node.name }))) return;
    try {
      await api("DELETE", `/api/nodes/${node.id}`);
      await onChange();
      onSelect(parent ? { type: "node", id: parent.id } : null);
    } catch (e) {
      setError(errorText(e));
    }
  }

  return (
    <section>
      <Breadcrumb idx={idx} node={node} onSelect={onSelect} />
      <div className="title-row">
        <h2>{node.name}</h2>
        <span className={"pill kind-" + node.kind}>{kindLabel[node.kind]}</span>
        <span className="spacer" />
        {admin && <button className="ghost" onClick={rename}>{t("Преименувай")}</button>}
        {canMove && !moving && <button className="ghost" onClick={() => setMoving(true)}>{t("Премести")}</button>}
        {canDelete && <button className="ghost danger" onClick={remove}>{t("Изтрий")}</button>}
      </div>
      {error && <div className="error">{error}</div>}
      {moving && <MoveCard me={me} idx={idx} node={node} sitesFull={sitesFull}
        onDone={async () => { setMoving(false); await onChange(); }} onCancel={() => setMoving(false)} />}
      <EmergencyCard node={node} />

      <div className="tabs">
        <button className={tab === "overview" ? "on" : ""} onClick={() => setTab("overview")}>{t("Общ преглед")}</button>
        <button className={tab === "campaigns" ? "on" : ""} onClick={() => setTab("campaigns")}>{t("Кампании")}</button>
        <button className={tab === "calendar" ? "on" : ""} onClick={() => setTab("calendar")}>{t("Календар")}</button>
        <button className={tab === "media" ? "on" : ""} onClick={() => setTab("media")}>{t("Медия")}</button>
      </div>

      {tab === "campaigns" && <CampaignList me={me} idx={idx} node={node} onSelect={onSelect} />}
      {tab === "calendar" && <CalendarView nodeId={node.id} onSelect={onSelect} />}
      {tab === "media" && <MediaLibrary me={me} idx={idx} node={node} />}
      {tab === "overview" && <>
      {node.kind !== "site" && (
        <div className="card">
          <h3>{t("Подзвена")}</h3>
          {children.length === 0 ? <p className="muted">{t("Няма подзвена.")}</p> : (
            <ul className="list">
              {children.map((c) => (
                <li key={c.id}>
                  <button className="link" onClick={() => onSelect({ type: "node", id: c.id })}>{c.name}</button>
                  <span className={"pill kind-" + c.kind}>{kindLabel[c.kind]}</span>
                  <span className="muted">{t("{n} устр.", { n: idx.devicesUnder(c).length })}</span>
                </li>
              ))}
            </ul>
          )}
          {admin && grows && <AddChild parent={node} sitesFull={sitesFull} onChange={onChange} onSelect={onSelect} />}
          {admin && grows && sitesFull && (
            <p className="muted small">{t("Пакетът ви е до {n} обекта. За още се обърнете към оператора на системата.", { n: plan.max_sites })}</p>
          )}
          {admin && !grows && <p className="muted small">{t("Направленията и обектите ги добавя операторът на системата.")}</p>}
        </div>
      )}

      <div className="card">
        <h3>{t("Устройства")} {devices.length > 0 && <span className="muted">({devices.length})</span>}</h3>
        <DeviceTable devices={devices} idx={idx} showSite={node.kind !== "site"} serverTime={serverTime} onSelect={onSelect} content={content} />
        {admin && node.kind === "site" && <PairDevice site={node} onChange={onChange} onSelect={onSelect} />}
        {staff && node.kind === "site" && <AddLinkDevice site={node} onChange={onChange} onSelect={onSelect} />}
      </div>

      {staff && node.parent_id === null && <PlanCard node={node} plan={plan} onChange={onChange} />}
      {staff && <UpdatesCard node={node} idx={idx} onChange={onChange} />}
      {node.kind === "site" && <TagsCard node={node} idx={idx} admin={admin} onChange={onChange} />}
      <PollCard node={node} />
      <BrandCard node={node} />

      {admin && <UsersSection me={me} idx={idx} node={node} />}
      {admin && <JournalCard nodeId={node.id} />}
      </>}
    </section>
  );
}

export function Breadcrumb({ idx, node, onSelect }: { idx: TreeIndex; node: TreeNode; onSelect: (s: Selection) => void }) {
  const chain = idx.chain(node).slice(0, -1);
  if (chain.length === 0) return null;
  return (
    <div className="crumbs">
      {chain.map((n) => (
        <span key={n.id}>
          <button className="link" onClick={() => onSelect({ type: "node", id: n.id })}>{n.name}</button> ›{" "}
        </span>
      ))}
    </div>
  );
}

const stateLabel = {
  get online() { return t("онлайн"); },
  get offline() { return t("офлайн"); },
  get pending() { return t("чака"); },
  get blocked() { return t("блокирано"); },
  get never() { return t("не се е свързвало"); },
};

export function DeviceTable({ devices, idx, showSite, serverTime, onSelect, content }: {
  devices: Device[]; idx: TreeIndex; showSite: boolean; serverTime: string; onSelect: (s: Selection) => void;
  /** Adds the column on whether each screen has got its campaigns. */
  content?: Map<number, DeviceContent>;
}) {
  if (devices.length === 0) return <p className="muted">{t("Няма устройства.")}</p>;
  return (
    <table className="table">
      <thead>
        <tr><th>{t("Устройство")}</th>{showSite && <th>{t("Обект")}</th>}<th>{t("Състояние")}</th><th>{t("Последно")}</th>{content && <th>{t("Съдържание")}</th>}</tr>
      </thead>
      <tbody>
        {devices.map((d) => {
          const st = deviceState(d, serverTime);
          const site = d.node_id !== null ? idx.byId.get(d.node_id) : undefined;
          return (
            <tr key={d.id}>
              <td><button className="link" onClick={() => onSelect({ type: "device", id: d.id })}>{d.name || t("Без име")}</button></td>
              {showSite && <td>{site?.name}</td>}
              <td><span className={"dot " + st} /> {stateLabel[st]}</td>
              <td className="muted">{ago(d.last_seen_at, serverTime)}</td>
              {content && <td>{d.status === "active" && d.node_id !== null ? <ContentSummary c={content.get(d.id)} /> : <span className="muted">—</span>}</td>}
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

function AddChild({ parent, sitesFull, onChange, onSelect }: { parent: TreeNode; sitesFull: boolean; onChange: () => Promise<void>; onSelect: (s: Selection) => void }) {
  const [kind, setKind] = useState<Kind>("group");
  const [name, setName] = useState("");
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      const n = await api<TreeNode>("POST", "/api/nodes", { parent_id: parent.id, kind, name });
      setName("");
      await onChange();
      onSelect({ type: "node", id: n.id });
    } catch (err) {
      setError(errorText(err));
    }
  }

  return (
    <form className="inline-form" onSubmit={submit}>
      <select value={kind} onChange={(e) => setKind(e.target.value as Kind)}>
        <option value="group">{t("Направление")}</option>
        {!sitesFull && <option value="site">{t("Обект")}</option>}
      </select>
      <input value={name} onChange={(e) => setName(e.target.value)} placeholder={kind === "site" ? t("Кафе Център") : t("Кафета")} required />
      <button className="primary">{t("Добави")}</button>
      {error && <span className="error">{error}</span>}
    </form>
  );
}

/** Pairs the player showing the code onto this site: what the client's
 *  admins do on the spot, without the operator's list of pending devices. */
function PairDevice({ site, onChange, onSelect }: { site: TreeNode; onChange: () => Promise<void>; onSelect: (s: Selection) => void }) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      const d = await api<Device>("POST", "/api/devices/pair", { code, site_id: site.id, name });
      setCode("");
      setName("");
      await onChange();
      onSelect({ type: "device", id: d.id });
    } catch (err) {
      setError(errorText(err));
    }
  }

  return (
    <form className="inline-form" onSubmit={submit}>
      <input className="mono code-input" value={code} onChange={(e) => setCode(e.target.value.toUpperCase())}
        maxLength={6} placeholder={t("Код от екрана")} required />
      <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("Име на екрана")} required />
      <button className="ghost">+ {t("Свържи плейър")}</button>
      {error && <span className="error">{error}</span>}
      <span className="muted small">{t("Пуснете Marquee Player на устройството: до минута той показва код от 6 знака. Въведете го тук.")}</span>
    </form>
  );
}

function AddLinkDevice({ site, onChange, onSelect }: { site: TreeNode; onChange: () => Promise<void>; onSelect: (s: Selection) => void }) {
  const [name, setName] = useState("");
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    try {
      const d = await api<Device>("POST", "/api/devices", { site_id: site.id, name });
      setName("");
      await onChange();
      onSelect({ type: "device", id: d.id });
    } catch (err) {
      setError(errorText(err));
    }
  }

  return (
    <form className="inline-form" onSubmit={submit}>
      <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("Име на екрана")} required />
      <button className="ghost">+ {t("Устройство с личен линк")}</button>
      {error && <span className="error">{error}</span>}
      <span className="muted small">{t("Самостоятелно регистриралите се устройства се свързват от „Чакащи устройства“.")}</span>
    </form>
  );
}

/** Moves the node under another division (or the client) of the same client,
 *  and may turn an empty division into a site or a site without screens into
 *  a division. The hub says what stands in the way, if anything does. */
function MoveCard({ me, idx, node, sitesFull, onDone, onCancel }: {
  me: User; idx: TreeIndex; node: TreeNode; sitesFull: boolean; onDone: () => Promise<void>; onCancel: () => void;
}) {
  const below = (n: TreeNode) => idx.chain(n).some((x) => x.id === node.id);
  const places = idx.nodes
    .filter((n) => n.client_id === node.client_id && !n.house && n.kind !== "site" && !below(n) && isAdminOf(me, n, idx))
    .sort((a, b) => idx.label(a).localeCompare(idx.label(b)));
  const [to, setTo] = useState(node.parent_id ?? 0);
  const [kind, setKind] = useState<Kind>(node.kind);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const hasUnits = (idx.children.get(node.id) ?? []).length > 0;
  const hasScreens = idx.devicesUnder(node).length > 0;
  const same = to === node.parent_id && kind === node.kind;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("POST", `/api/nodes/${node.id}/move`, { parent_id: to, kind });
      await onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="card" onSubmit={submit}>
      <h3>{t("Премести „{name}“", { name: node.name })}</h3>
      <label>{t("Под")}
        <select value={to} onChange={(e) => setTo(Number(e.target.value))}>
          {places.map((n) => <option key={n.id} value={n.id}>{idx.label(n)}</option>)}
        </select>
      </label>
      <fieldset>
        <legend>{t("Тип")}</legend>
        <label className="radio"><input type="radio" checked={kind === "group"} disabled={hasScreens && node.kind === "site"} onChange={() => setKind("group")} />
          {t("Направление: може да има звена под себе си")}</label>
        <label className="radio"><input type="radio" checked={kind === "site"} disabled={hasUnits || (sitesFull && node.kind !== "site")} onChange={() => setKind("site")} />
          {t("Обект: към него се свързват екрани")}</label>
      </fieldset>
      <p className="muted small">{t("Всичко под звеното (обекти, екрани, кампании и файлове) се мести с него. Екраните започват да получават кампаниите на новото място, а тези на мястото, което напуска, спират.")}</p>
      {error && <div className="error">{error}</div>}
      <div className="row">
        <button className="primary" disabled={busy || same || !to}>{t("Премести")}</button>
        <button type="button" className="ghost" onClick={onCancel}>{t("Отказ")}</button>
      </div>
    </form>
  );
}
