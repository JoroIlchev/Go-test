import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { fitWarnings } from "./deviceFit";
import {
  api, errorText, type CampaignDetail, type CampaignSpec, type CampaignVersion, type Device, type Media, type TimeWindow, type TreeNode, type User,
} from "./api";
import { can, formatDuration, portrait, reaches, type TreeIndex } from "./model";
import type { Selection } from "./App";
import { StateBadge } from "./CampaignList";
import { SlideshowDialog } from "./SlideshowDialog";
import { SideZone, ZoneLoop, zoneRects } from "./SideZone";
import { ClockCard, ClockFace } from "./ClockCard";
import { lang, locale, t } from "./i18n";
import { deviceHasTag, hasTag, TagPicker } from "./SiteTags";

interface Props {
  me: User;
  idx: TreeIndex;
  id: number;
  onSelect: (s: Selection) => void;
}

// As many daily windows as the hub accepts (schedule.MaxWindows).
const MAX_WINDOWS = 6;
const DAYS = ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Нд"];
const kindLabel = { image: "Снимка", video: "Видео", audio: "Аудио" };
const when = (iso: string) => new Date(iso).toLocaleString(locale());
const DEFAULT_IMAGE_S = 8;
const EVERY = [2, 3, 4, 5, 6, 8, 10];

export function CampaignEditor({ me, idx, id, onSelect }: Props) {
  const [c, setC] = useState<CampaignDetail | null>(null);
  const [name, setName] = useState("");
  const [spec, setSpec] = useState<CampaignSpec | null>(null);
  const [dirty, setDirty] = useState(false);
  const [library, setLibrary] = useState<Media[]>([]);
  const [error, setError] = useState("");
  const [msg, setMsg] = useState("");
  const [preview, setPreview] = useState(false);
  const [slideshow, setSlideshow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [sequence, setSequence] = useState<number[]>([]);

  const apply = useCallback((d: CampaignDetail) => {
    setC(d);
    setName(d.name);
    setSpec({ ...d.draft, days: d.draft.days ?? [] });
    setDirty(false);
  }, []);

  useEffect(() => {
    api<CampaignDetail>("GET", `/api/campaigns/${id}`).then(apply).catch((e) => setError(errorText(e)));
  }, [id, apply]);

  const loadLibrary = useCallback((nodeId: number) =>
    api<{ items: Media[] }>("GET", `/api/media?node_id=${nodeId}`).then((r) => setLibrary(r.items)).catch(() => {}), []);

  useEffect(() => {
    if (c) loadLibrary(c.node_id);
  }, [c?.node_id, loadLibrary]); // eslint-disable-line react-hooks/exhaustive-deps

  // Poll while a video made from the playlist is still rendering.
  const processing = library.some((m) => m.status === "processing");
  useEffect(() => {
    if (!processing || !c) return;
    const t = setInterval(() => loadLibrary(c.node_id), 3000);
    return () => clearInterval(t);
  }, [processing, c?.node_id, loadLibrary]); // eslint-disable-line react-hooks/exhaustive-deps

  // The order the player will use (one cycle), from the hub's own rules.
  const seqKey = spec ? JSON.stringify([spec.items, spec.order]) : "";
  useEffect(() => {
    if (!spec || spec.items.length === 0) {
      setSequence([]);
      return;
    }
    const t = setTimeout(() => {
      api<{ sequence: number[] }>("POST", "/api/campaigns/sequence", { spec })
        .then((r) => setSequence(r.sequence)).catch(() => setSequence(spec.items.map((_, i) => i)));
    }, 250);
    return () => clearTimeout(t);
  }, [seqKey]); // eslint-disable-line react-hooks/exhaustive-deps

  const owner = c ? idx.byId.get(c.node_id) : undefined;
  const byId = useMemo(() => new Map(library.map((m) => [m.id, m])), [library]);

  // Media uploaded below the campaign's node is not available on all its targets.
  const usable = useMemo(() => library.filter((m) => {
    if (!c) return false;
    const n = idx.byId.get(m.node_id);
    if (!n || m.node_id === c.node_id) return true;
    return !idx.chain(n).some((x) => x.id === c.node_id);
  }), [library, c, idx]);

  if (error && !c) return <section><div className="error">{error}</div></section>;
  if (!c || !spec) return null;

  const editable = c.can_edit;
  const set = (patch: Partial<CampaignSpec>) => { setSpec({ ...spec, ...patch }); setDirty(true); setMsg(""); };

  async function run(fn: () => Promise<CampaignDetail | void>, ok?: string) {
    setBusy(true);
    setError("");
    setMsg("");
    try {
      const d = await fn();
      if (d) apply(d);
      if (ok) setMsg(ok);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const save = () => api<CampaignDetail>("PUT", `/api/campaigns/${id}/draft`, { name, spec });
  const move = (to: TreeNode) => run(async () => {
    if (dirty) await save();
    return api<CampaignDetail>("POST", `/api/campaigns/${id}/move`, { node_id: to.id });
  }, t("Кампанията е преместена в „{name}“. Отметнете къде да се излъчва и публикувайте.", { name: to.name }));
  const publish = () => run(async () => {
    if (dirty) await save();
    return api<CampaignDetail>("POST", `/api/campaigns/${id}/publish`);
  }, c.needs_review ? t("Изпратено за одобрение.") : t("Публикувано. Устройствата ще го получат при следващата си проверка."));

  const itemMs = (it: CampaignSpec["items"][number]) => {
    const m = byId.get(it.media_id);
    if (!m) return 0;
    return m.kind === "image" ? (it.duration_s || DEFAULT_IMAGE_S) * 1000 : it.duration_s ? it.duration_s * 1000 : m.duration_ms;
  };
  const seq = sequence.filter((i) => i < spec.items.length);
  const totalMs = seq.reduce((s, i) => s + itemMs(spec.items[i]), 0);

  const pending = c.versions.find((v) => v.status === "pending");

  return (
    <section>
      {owner && (
        <div className="crumbs">
          {t("Кампания на ниво")}{" "}
          <strong><button className="link" onClick={() => onSelect({ type: "node", id: owner.id })}>{idx.label(owner)}</button></strong>
        </div>
      )}
      <div className="title-row">
        <input className="title-input" value={name} disabled={!editable}
          onChange={(e) => { setName(e.target.value); setDirty(true); }} />
        <StateBadge state={c.state} />
        <span className="spacer" />
        <button className="ghost" onClick={() => setPreview(true)} disabled={spec.items.length === 0}>▶ {t("Преглед")}</button>
        {dirty
          ? <button className="ghost" disabled title={t("Първо запазете черновата")}>{t("Изтегли кампанията")}</button>
          : <a className="ghost btn-link" href={`/api/campaigns/${id}/export`}
              title={t("Файл с черновата и файловете ѝ, за да я внесете на друг хъб (Кампании → Внеси от файл)")}>{t("Изтегли кампанията")}</a>}
        {owner && can(me, owner, idx, "create") && (
          <button className="ghost" disabled={busy || dirty} title={dirty ? t("Първо запазете черновата") : t("Нова кампания със същия плейлист, екрани и график, като чернова")}
            onClick={() => run(async () => {
              const r = await api<{ id: number }>("POST", `/api/campaigns/${id}/duplicate`);
              onSelect({ type: "campaign", id: r.id });
            })}>{t("Дублирай")}</button>
        )}
        {editable && <button className="ghost" disabled={busy || !dirty} onClick={() => run(save, t("Черновата е запазена."))}>{t("Запази чернова")}</button>}
        {c.can_publish && (
          <button className="primary" disabled={busy || (!dirty && !c.draft_dirty)} onClick={publish}>
            {c.needs_review ? t("Изпрати за одобрение") : t("Публикувай")}
          </button>
        )}
      </div>
      {error && <div className="error">{error}</div>}
      {msg && <div className="ok">{msg}</div>}
      {dirty && <div className="notice small">{t("Има незапазени промени.")}</div>}
      {!dirty && c.draft_dirty && c.live && <div className="notice small">{t("Черновата се различава от излъчваната v{n}. Публикувайте, за да влезе в сила.", { n: c.live.number })}</div>}

      {c.live && (
        <div className="card live-card">
          <div>
            <strong>{t("На живо: v{n}", { n: c.live.number })}</strong>
            <span className="muted"> · {t("публикувана {when} от {who}", { when: when(c.live.created_at), who: c.live.created_by_name })}</span>
          </div>
          <div className="ready">
            <span className="bar"><span style={{ width: c.devices ? `${(100 * c.ready) / c.devices}%` : "0%" }} /></span>
            <span>{t("Получили я:")} <strong>{c.ready}/{c.devices}</strong> {t("устройства")}</span>
          </div>
          {c.late > 0 && c.latest_check && (
            <div className="notice small late">
              ⚠ {c.late === 1
                ? t("1 устройство ще провери чак след началото на кампанията (последното в {when}).", { when: when(c.latest_check) })
                : t("{n} устройства ще проверят чак след началото на кампанията (последното в {when}).", { n: c.late, when: when(c.latest_check) })}
              {" "}{t("Дотогава те ще показват старото съдържание. Публикувайте по-рано или сменете графика на проверките в звеното.")}
            </div>
          )}
          {c.can_publish && <button className="ghost danger" disabled={busy}
            onClick={() => confirm(t("Кампанията спира да се излъчва при следващата проверка на устройствата. Продължаваме?")) &&
              run(() => api<CampaignDetail>("POST", `/api/campaigns/${id}/live`, { version_id: 0 }), t("Кампанията е спряна."))}>{t("Спри")}</button>}
        </div>
      )}

      {pending && c.can_admin && (
        <ReviewBox v={pending} busy={busy} onReview={(approve, comment) =>
          run(() => api<CampaignDetail>("POST", `/api/campaigns/${id}/versions/${pending.id}/review`, { approve, comment }),
            approve ? t("Одобрено и публикувано.") : t("Отхвърлено."))} />
      )}

      <div className="editor-grid">
        <div className="card">
          <div className="title-row">
            <h3>{t("Плейлист")}</h3>
            <span className="spacer" />
            <span className="muted small">{t("{n} елемента · цикъл", { n: spec.items.length })} {seq.length > spec.items.length && t("{n} показвания, ", { n: seq.length })}{formatDuration(totalMs)}</span>
            {editable && spec.items.some((it) => byId.get(it.media_id)?.kind === "image") && (
              <button className="ghost" onClick={() => setSlideshow(true)} title={t("Слива снимките в едно видео с плавни преходи")}>🎬 {t("Направи видео")}</button>
            )}
          </div>
          <Playlist spec={spec} byId={byId} editable={editable} onChange={(items) => set({ items })} />
          <SequenceStrip spec={spec} seq={seq} byId={byId} />
          <FitWarnings warnings={fitWarnings(spec, idx, byId, owner)} />
          <div className="grid2" style={{ marginTop: 12 }}>
            <label>{t("Ред на излъчване")}
              <select value={spec.order ?? ""} disabled={!editable} onChange={(e) => set({ order: e.target.value as CampaignSpec["order"] })}>
                <option value="">{t("По реда в списъка")}</option>
                <option value="shuffle">{t("Разбъркан (всеки ден различен, на всяко устройство различен)")}</option>
              </select>
            </label>
            <label>{t("Фонова музика")}
              <select value={spec.audio_id ?? 0} disabled={!editable} onChange={(e) => set({ audio_id: Number(e.target.value) || undefined })}>
                <option value={0}>{t("Без музика")}</option>
                {usable.filter((m) => m.kind === "audio" && m.status === "ready").map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </select>
            </label>
            <label>{t("Изображението на екрана")}
              <select value={spec.fit} disabled={!editable} onChange={(e) => set({ fit: e.target.value as CampaignSpec["fit"] })}>
                <option value="meet">{t("Цялото, с черни ленти при нужда")}</option>
                <option value="slice">{t("Запълва екрана, изрязва краищата")}</option>
                <option value="fill">{t("Разтяга се до размера на екрана")}</option>
              </select>
            </label>
          </div>
        </div>

        {editable && (
          <div className="card picker">
            <h3>{t("Библиотека")}</h3>
            <p className="muted small">{t("Натиснете файл, за да го добавите в края. Нови файлове се качват от раздел „Медия“.")}</p>
            <div className="picker-grid">
              {usable.filter((m) => m.kind !== "audio").map((m) => (
                <button key={m.id} className="pick" disabled={m.status !== "ready"} title={m.name}
                  onClick={() => set({ items: [...spec.items, { media_id: m.id, duration_s: m.kind === "image" ? DEFAULT_IMAGE_S : 0 }] })}>
                  {m.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" loading="lazy" /> : <span className="thumb-icon">▶</span>}
                  <span className="pick-name">{m.name}</span>
                  {m.warnings.some((w) => w.level === "error") && <span className="pick-warn" title={t("Може да не тръгне на Android")}>!</span>}
                </button>
              ))}
              {usable.length === 0 && <p className="muted small">{t("Библиотеката е празна.")}</p>}
            </div>
          </div>
        )}
      </div>

      <SideZone spec={spec} images={usable.filter((m) => m.kind === "image")} byId={byId} editable={editable}
        onChange={(zone) => set({ zone })} />

      <ClockCard spec={spec} editable={editable} onChange={(clock) => set({ clock })} />

      <Schedule spec={spec} owner={owner} idx={idx} editable={editable && !busy} onChange={set} onMove={move} />

      <Versions c={c} busy={busy} onLive={(v) => run(() => api<CampaignDetail>("POST", `/api/campaigns/${id}/live`, { version_id: v.id }), t("v{n} е на живо.", { n: v.number }))}
        onLoad={(v) => { setSpec({ ...v.spec, days: v.spec.days ?? [] }); setDirty(true); setMsg(t("Черновата е заредена от v{n}. Запазете или публикувайте.", { n: v.number })); }} />

      {editable && !c.live && (
        <div><button className="ghost danger" onClick={() => confirm(t("Да изтрия ли кампания „{name}“ с всичките ѝ версии?", { name: c.name })) &&
          run(async () => { await api("DELETE", `/api/campaigns/${id}`); onSelect({ type: "node", id: c.node_id }); })}>{t("Изтрий кампанията")}</button></div>
      )}

      {slideshow && (
        <SlideshowDialog nodeId={c.node_id} library={usable} initialName={t("{name} (видео)", { name })}
          initial={{
            items: spec.items.filter((it) => byId.get(it.media_id)?.kind === "image")
              .map((it) => ({ media_id: it.media_id, duration_s: it.duration_s || DEFAULT_IMAGE_S })),
            audio_id: spec.audio_id,
            background: spec.fit === "slice" ? "crop" : "blur",
          }}
          replaceLabel={t("замени снимките в плейлиста с видеото")}
          onClose={() => setSlideshow(false)}
          onCreated={(m, sh, replace) => {
            setSlideshow(false);
            setLibrary((l) => [m, ...l]);
            if (!replace) {
              setMsg(t("Видеото се прави и ще се появи в библиотеката до минута."));
              return;
            }
            // The video takes the place of the first image; the others go.
            // Music baked into the video must not also play over it.
            const used = new Set(sh.items.map((it) => it.media_id));
            const at = spec.items.findIndex((it) => used.has(it.media_id));
            const items = spec.items.filter((it, i) => i === at || !used.has(it.media_id))
              .map((it) => (used.has(it.media_id) ? { media_id: m.id, duration_s: 0 } : it));
            set({ items, audio_id: sh.audio_id && sh.audio_id === spec.audio_id ? undefined : spec.audio_id });
            setMsg(t("Видеото се прави (обикновено под минута) и вече е в плейлиста. Запазете и публикувайте, когато стане готово."));
          }} />
      )}

      {preview && <PreviewPlayer spec={spec} seq={seq} byId={byId} onClose={() => setPreview(false)} />}
    </section>
  );
}

function Playlist({ spec, byId, editable, onChange }: {
  spec: CampaignSpec; byId: Map<number, Media>; editable: boolean; onChange: (items: CampaignSpec["items"]) => void;
}) {
  const dragFrom = useRef<number | null>(null);
  const [over, setOver] = useState<number | null>(null);
  const items = spec.items;

  function move(from: number, to: number) {
    if (from === to) return;
    const next = [...items];
    const [it] = next.splice(from, 1);
    next.splice(to, 0, it);
    onChange(next);
  }

  if (items.length === 0) return <div className="empty-playlist">{t("Добавете снимки или видеа от библиотеката вдясно.")}</div>;
  return (
    <ol className="playlist">
      {items.map((it, i) => {
        const m = byId.get(it.media_id);
        return (
          <li key={i} className={over === i ? "over" : ""} draggable={editable}
            onDragStart={(e) => {
              dragFrom.current = i;
              // Without data some browsers (Firefox) never start the drag.
              e.dataTransfer.effectAllowed = "move";
              e.dataTransfer.setData("text/plain", String(i));
            }}
            onDragEnter={(e) => { if (dragFrom.current !== null) e.preventDefault(); }}
            onDragOver={(e) => {
              if (dragFrom.current === null) return;
              e.preventDefault();
              e.dataTransfer.dropEffect = "move";
              if (over !== i) setOver(i);
            }}
            onDrop={(e) => { e.preventDefault(); setOver(null); if (dragFrom.current !== null) move(dragFrom.current, i); dragFrom.current = null; }}
            onDragEnd={() => { dragFrom.current = null; setOver(null); }}>
            {editable && <span className="grip" title={t("Влачете за пренареждане")}>⋮⋮</span>}
            <span className="pl-num">{i + 1}</span>
            <span className="pl-thumb">{m?.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" draggable={false} /> : "▶"}</span>
            <span className="pl-name">
              {m?.name ?? `#${it.media_id}`}
              <span className="muted small"> {m ? t(kindLabel[m.kind]) : ""}{m?.kind === "video" && m.duration_ms > 0 && ` · ${formatDuration(m.duration_ms)}`}</span>
            </span>
            {m?.kind === "image" ? (
              <label className="dur">
                <input type="number" min={1} max={3600} step={1} value={it.duration_s || DEFAULT_IMAGE_S} disabled={!editable}
                  onChange={(e) => onChange(items.map((x, j) => (j === i ? { ...x, duration_s: Number(e.target.value) } : x)))} /> {t("сек")}
              </label>
            ) : <span className="dur muted small">{t("до края")}</span>}
            <select className="every" value={it.every ?? 0} disabled={!editable} title={t("Колко често се показва")}
              onChange={(e) => onChange(items.map((x, j) => (j === i ? { ...x, every: Number(e.target.value) || undefined } : x)))}>
              <option value={0}>{t("веднъж в цикъла")}</option>
              {EVERY.map((n) => <option key={n} value={n}>{everyLabel(n)}</option>)}
            </select>
            {editable && (
              <span className="pl-actions">
                <button className="ghost icon" disabled={i === 0} onClick={() => move(i, i - 1)} aria-label={t("Нагоре")}>↑</button>
                <button className="ghost icon" disabled={i === items.length - 1} onClick={() => move(i, i + 1)} aria-label={t("Надолу")}>↓</button>
                <button className="ghost icon danger" onClick={() => onChange(items.filter((_, j) => j !== i))} aria-label={t("Махни")}>✕</button>
              </span>
            )}
          </li>
        );
      })}
    </ol>
  );
}

// "every 2nd" etc.: Bulgarian ordinals end in -ри/-ти/-и, English in -nd/-rd/-th.
function everyLabel(n: number): string {
  if (lang() === "en") return `every ${n}${n === 2 ? "nd" : n === 3 ? "rd" : "th"}`;
  return `всеки ${n}-${n === 2 ? "ри" : n <= 4 ? "ти" : "и"}`;
}

function FitWarnings({ warnings }: { warnings: string[] }) {
  if (warnings.length === 0) return null;
  return (
    <div className="notice small fit-warnings">
      <strong>⚠ {t("На някои устройства няма да изглежда добре")}</strong>
      <ul>{warnings.map((w) => <li key={w}>{w}</li>)}</ul>
    </div>
  );
}

/** One cycle of the playlist the way the player shows it. */
function SequenceStrip({ spec, seq, byId }: { spec: CampaignSpec; seq: number[]; byId: Map<number, Media> }) {
  const special = spec.order === "shuffle" || spec.items.some((it) => (it.every ?? 0) >= 2);
  if (!special || seq.length === 0) return null;
  const shown = seq.slice(0, 60);
  return (
    <div className="seq-strip">
      <div className="muted small">
        {spec.order === "shuffle"
          ? t("Ред на излъчване (един цикъл, пример — всяко устройство има свой ред всеки ден):")
          : t("Ред на излъчване (един цикъл):")}
      </div>
      <div className="seq-row">
        {shown.map((i, k) => {
          const it = spec.items[i];
          const m = it && byId.get(it.media_id);
          return (
            <span key={k} className={"seq-cell" + ((it?.every ?? 0) >= 2 ? " focus" : "")} title={m?.name}>
              {m?.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" draggable={false} /> : <span>{i + 1}</span>}
              <small>{i + 1}</small>
            </span>
          );
        })}
        {seq.length > shown.length && <span className="muted small">{t("… още {n}", { n: seq.length - shown.length })}</span>}
      </div>
    </div>
  );
}

function Schedule({ spec, owner, idx, editable, onChange, onMove }: {
  spec: CampaignSpec; owner?: TreeNode; idx: TreeIndex; editable: boolean; onChange: (p: Partial<CampaignSpec>) => void;
  onMove: (to: TreeNode) => void;
}) {
  // The operator's own ads may play on any client's screens.
  const house = owner?.house ?? false;
  // Where the campaign could move up to, to reach more sites; the top first.
  const ups = owner && !house ? idx.chain(owner).slice(0, -1) : [];
  const [moveTo, setMoveTo] = useState<number | null>(null);
  const target = ups.find((n) => n.id === moveTo) ?? ups[0];
  const nodes = !owner ? [] : house
    ? (idx.children.get(null) ?? []).filter((n) => !n.house).flatMap((n) => subtree(idx, n))
    : subtree(idx, owner);
  const days = spec.days ?? [];
  const windowOn = spec.time_from !== "" || spec.time_to !== "";
  // The first window lives in time_from/time_to, the others in times.
  const windows = windowOn ? [{ from: spec.time_from, to: spec.time_to }, ...(spec.times ?? [])] : [];
  const setWindows = (ws: TimeWindow[]) => onChange(ws.length
    ? { time_from: ws[0].from, time_to: ws[0].to, times: ws.length > 1 ? ws.slice(1) : undefined }
    : { time_from: "", time_to: "", times: undefined });
  const setWindow = (i: number, p: Partial<TimeWindow>) => setWindows(windows.map((w, j) => (j === i ? { ...w, ...p } : w)));
  const toggleTarget = (id: number) =>
    onChange({ targets: spec.targets.includes(id) ? spec.targets.filter((t) => t !== id) : [...spec.targets, id] });
  const picked = spec.devices ?? [];
  const toggleDevice = (id: number) => {
    const next = picked.includes(id) ? picked.filter((d) => d !== id) : [...picked, id];
    onChange({ devices: next.length ? next : undefined });
  };
  // A checked node or label covers its screens; they show as checked and fixed.
  const covered = (n: TreeNode) => idx.chain(n).some((x) => spec.targets.includes(x.id)) || (!house && hasTag(n, spec.tags));
  const shapeOK = (d: Device) => !spec.screens || portrait(d) === (spec.screens === "portrait");
  const screens = nodes.flatMap(({ node }) => node.kind === "site" ? idx.devicesUnder(node).filter((d) => d.status === "active") : []);
  const reached = screens.filter((d) => reaches(spec, idx, d, owner)).length;

  return (
    <div className="card">
      <h3>{t("Къде и кога")}</h3>
      <div className="schedule-grid">
        <fieldset>
          <legend>{t("Излъчва се в")}</legend>
          {owner && !house && owner.kind !== "client" && (
            <div className="move-note">
              <p className="small">{t("Кампанията е на ниво „{name}“ и може да се излъчва само там и под него. Другите обекти на клиента не се виждат тук.", { name: owner.name })}</p>
              {editable && target && (
                <div className="inline-form">
                  <select value={target.id} onChange={(e) => setMoveTo(Number(e.target.value))}>
                    {ups.map((n) => <option key={n.id} value={n.id}>{idx.label(n)}</option>)}
                  </select>
                  <button type="button" onClick={() => onMove(target)}>{t("Премести по-нагоре")}</button>
                </div>
              )}
            </div>
          )}
          {nodes.length === 0 && <p className="muted small">{t("{n} звена", { n: spec.targets.length })}</p>}
          {!house && <TagPicker sites={nodes.map((x) => x.node).filter((n) => n.kind === "site")} devices={screens} value={spec.tags} disabled={!editable}
            onChange={(tags) => onChange({ tags })} />}
          <div className="shape-picker">
            <span className="small strong">{t("Екрани")}</span>
            {([["", "Всички"], ["landscape", "Само хоризонталните"], ["portrait", "Само вертикалните"]] as const).map(([v, label]) => (
              <label key={v} className="radio small"><input type="radio" disabled={!editable} checked={(spec.screens ?? "") === v}
                onChange={() => onChange({ screens: v || undefined })} />{t(label)}</label>
            ))}
          </div>
          {nodes.map(({ node, depth }) => (
            <div key={node.id}>
              <label className="check" style={{ paddingLeft: depth * 18 }}>
                <input type="checkbox" disabled={!editable} checked={spec.targets.includes(node.id)} onChange={() => toggleTarget(node.id)} />
                {node.name} <span className="muted small">{t("{n} устр.", { n: idx.devicesUnder(node).length })}</span>
                {!house && hasTag(node, spec.tags) && <span className="chip small">🏷 {t("по етикет")}</span>}
              </label>
              {node.kind === "site" && idx.devicesUnder(node).filter((d) => d.status === "active").map((d) => {
                const viaTag = !house && deviceHasTag(d, spec.tags);
                const viaNode = covered(node) || viaTag;
                const fits = shapeOK(d);
                return (
                  <label key={`d${d.id}`} className={"check small" + (fits ? "" : " off")} style={{ paddingLeft: (depth + 1) * 18 }}
                    title={fits ? undefined : t("Не е от избраната ориентация: кампанията не върви на него")}>
                    <input type="checkbox" disabled={!editable || viaNode} checked={viaNode || picked.includes(d.id)} onChange={() => toggleDevice(d.id)} />
                    📺 {d.name} <span className="muted small">{portrait(d) ? t("вертикален") : t("хоризонтален")}</span>
                    {viaTag && <span className="chip small">🏷 {t("по етикет")}</span>}
                  </label>
                );
              })}
            </div>
          ))}
          <p className="muted small">{t("Отметнато звено включва и всичко под него, също и бъдещи устройства. Отметнат телевизор получава кампанията само той — например часовник само на входа.")}</p>
          {screens.length > 0 && <p className="small strong">{t("Кампанията стига до {n} от {m} екрана тук.", { n: reached, m: screens.length })}</p>}
        </fieldset>

        <fieldset>
          <legend>{t("Период")}</legend>
          <div className="grid2">
            <label>{t("От")}
              <input type="datetime-local" value={spec.start} disabled={!editable} onChange={(e) => onChange({ start: e.target.value })} />
            </label>
            <label>{t("До")}
              <input type="datetime-local" value={spec.end} disabled={!editable} onChange={(e) => onChange({ end: e.target.value })} />
            </label>
          </div>
          <p className="muted small">{t("Празно „От“ = веднага. Празно „До“ = без край. Часовете са по българско време, а устройствата превключват сами точно в този момент.")}</p>

          <div className="days">
            {DAYS.map((d, i) => (
              <button key={d} type="button" disabled={!editable} className={days.includes(i + 1) ? "on" : ""}
                onClick={() => onChange({ days: days.includes(i + 1) ? days.filter((x) => x !== i + 1) : [...days, i + 1].sort() })}>{t(d)}</button>
            ))}
            <span className="muted small">{days.length === 0 ? t("всеки ден") : ""}</span>
          </div>

          <label className="check">
            <input type="checkbox" disabled={!editable} checked={windowOn}
              onChange={(e) => setWindows(e.target.checked ? [{ from: "11:00", to: "14:00" }] : [])} />
            {t("Само в определени часове")}
          </label>
          {windows.map((w, i) => (
            <div key={i} className="time-window">
              <label>{t("От час")}<input type="time" value={w.from} disabled={!editable} onChange={(e) => setWindow(i, { from: e.target.value })} /></label>
              <label>{t("До час")}<input type="time" value={w.to} disabled={!editable} onChange={(e) => setWindow(i, { to: e.target.value })} /></label>
              {editable && windows.length > 1 && (
                <button type="button" className="ghost icon danger" onClick={() => setWindows(windows.filter((_, j) => j !== i))} aria-label={t("Махни")}>✕</button>
              )}
            </div>
          ))}
          {windowOn && editable && windows.length < MAX_WINDOWS && (
            <button type="button" className="ghost" onClick={() => setWindows([...windows, { from: "18:00", to: "21:00" }])}>+ {t("Още часове")}</button>
          )}
          {windows.length > 1 && <p className="muted small">{t("Например закуска 07:00–10:00 и вечеря 18:00–22:00. Часовете може да минават след полунощ.")}</p>}
        </fieldset>

        {house ? (
        <fieldset>
          <legend>{t("Колко често")}</legend>
          <label>{t("Пъти на ден")}
            <input type="number" min={1} max={200} value={spec.per_day ?? 10} disabled={!editable}
              onChange={(e) => onChange({ per_day: Math.max(1, Math.min(200, Number(e.target.value) || 1)) })} />
          </label>
          <p className="muted small">
            {t("Рекламата се пуска веднъж (целият плейлист) толкова пъти на ден, равномерно в часовете, в които екранът на клиента показва съдържание, и в рамките на периода и часовете отляво. После съдържанието на клиента продължава от началото на плейлиста си.")}
          </p>
        </fieldset>
        ) : (
        <fieldset>
          <legend>{t("Приоритет")}</legend>
          <label className="radio"><input type="radio" disabled={!editable} checked={spec.priority === -1} onChange={() => onChange({ priority: -1 })} />
            {t("Резервен: върви само когато за екрана няма друга кампания (основен цикъл, лого)")}</label>
          <label className="radio"><input type="radio" disabled={!editable} checked={spec.priority === 0} onChange={() => onChange({ priority: 0 })} />
            {t("Нормален: редува се с другите нормални кампании")}</label>
          <label className="radio"><input type="radio" disabled={!editable} checked={spec.priority === 1} onChange={() => onChange({ priority: 1 })} />
            {t("Висок: докато е активна, заменя нормалните (промоции, Черен петък)")}</label>
        </fieldset>
        )}
      </div>
    </div>
  );
}

function subtree(idx: TreeIndex, root: TreeNode, depth = 0): { node: TreeNode; depth: number }[] {
  const out = [{ node: root, depth }];
  for (const ch of idx.children.get(root.id) ?? []) out.push(...subtree(idx, ch, depth + 1));
  return out;
}

const versionStatus = { pending: "чака одобрение", approved: "одобрена", rejected: "отхвърлена" };

function Versions({ c, busy, onLive, onLoad }: {
  c: CampaignDetail; busy: boolean; onLive: (v: CampaignVersion) => void; onLoad: (v: CampaignVersion) => void;
}) {
  if (c.versions.length === 0) return null;
  return (
    <div className="card">
      <h3>{t("Версии")}</h3>
      <table className="table">
        <thead><tr><th>{t("Версия")}</th><th>{t("Статус")}</th><th>{t("Публикувал")}</th><th>{t("Прегледал")}</th><th /></tr></thead>
        <tbody>
          {c.versions.map((v) => {
            const live = c.live?.id === v.id;
            return (
              <tr key={v.id}>
                <td><strong>v{v.number}</strong>{live && <span className="tag st-active" style={{ marginLeft: 6 }}>{t("на живо")}</span>}</td>
                <td>{t(versionStatus[v.status])}{v.review_comment && <div className="muted small">„{v.review_comment}“</div>}</td>
                <td className="small">{v.created_by_name}<div className="muted">{when(v.created_at)}</div></td>
                <td className="small">{v.reviewed_by_name || "—"}</td>
                <td className="row-actions">
                  {c.can_publish && v.status === "approved" && !live && <button className="link small" disabled={busy} onClick={() => onLive(v)}>{t("Пусни тази")}</button>}
                  {c.can_edit && <button className="link small" onClick={() => onLoad(v)}>{t("Зареди в черновата")}</button>}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function ReviewBox({ v, busy, onReview }: { v: CampaignVersion; busy: boolean; onReview: (approve: boolean, comment: string) => void }) {
  const [comment, setComment] = useState("");
  return (
    <div className="card review">
      <strong>{t("v{n} чака вашето одобрение", { n: v.number })}</strong>
      <span className="muted small"> · {t("изпратена от {who}, {when}", { who: v.created_by_name, when: when(v.created_at) })}</span>
      <p className="muted small">{t("Прегледайте плейлиста и графика по-долу. Те показват черновата, която може да е по-нова от v{n}; самата версия можете да заредите от таблицата „Версии“.", { n: v.number })}</p>
      <div className="inline-form">
        <input value={comment} onChange={(e) => setComment(e.target.value)} placeholder={t("Коментар (по желание)")} style={{ flex: 1 }} />
        <button className="primary" disabled={busy} onClick={() => onReview(true, comment)}>{t("Одобри и публикувай")}</button>
        <button className="ghost danger" disabled={busy} onClick={() => onReview(false, comment)}>{t("Отхвърли")}</button>
      </div>
    </div>
  );
}

/** Plays the playlist in the browser roughly the way the player will. */
function PreviewPlayer({ spec, seq, byId, onClose }: { spec: CampaignSpec; seq: number[]; byId: Map<number, Media>; onClose: () => void }) {
  const items = (seq.length ? seq : spec.items.map((_, i) => i)).map((i) => spec.items[i])
    .filter((it) => byId.get(it.media_id)?.status === "ready");
  const [i, setI] = useState(0);
  const next = useCallback(() => setI((x) => (items.length ? (x + 1) % items.length : 0)), [items.length]);
  const it = items[i];
  const m = it ? byId.get(it.media_id) : undefined;
  const audio = spec.audio_id ? byId.get(spec.audio_id) : undefined;

  useEffect(() => {
    if (!m || m.kind !== "image") return;
    const t = setTimeout(next, (it.duration_s || DEFAULT_IMAGE_S) * 1000);
    return () => clearTimeout(t);
  }, [i, m, it, next]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const fit = spec.fit === "fill" ? "fill" : spec.fit === "slice" ? "cover" : "contain";
  const zone = spec.zone?.items.length ? spec.zone : undefined;
  const rects = zone ? zoneRects(zone) : undefined;
  return (
    <div className="modal-back" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="title-row">
          <h3>{t("Преглед")}</h3>
          <span className="muted small">{items.length ? `${i + 1} / ${items.length}` : ""}</span>
          <span className="spacer" />
          <button className="ghost" onClick={next} disabled={items.length < 2}>{t("Следващ")} ›</button>
          <button className="ghost" onClick={onClose}>{t("Затвори")}</button>
        </div>
        <div className="screen16x9">
          <div className="preview-main" style={rects?.main}>
            {m?.kind === "image" && <img key={i} src={`/api/media/${m.id}/file?v=${m.sha256.slice(0, 12)}`} alt="" style={{ objectFit: fit }} />}
            {m?.kind === "video" && <video key={i} src={`/api/media/${m.id}/file?v=${m.sha256.slice(0, 12)}`} autoPlay muted={!!audio} onEnded={next}
              style={{ objectFit: fit }} />}
            {!m && <span className="muted">{t("Няма готови елементи.")}</span>}
          </div>
          {zone && rects && <ZoneLoop zone={zone} byId={byId} style={rects.zone} />}
          {spec.clock && <ClockFace clock={spec.clock} />}
        </div>
        {audio && <audio src={`/api/media/${audio.id}/file`} autoPlay loop controls />}
        <p className="muted small">{t("Прегледът е в браузъра. На устройството преходите и времената може леко да се различават.")}</p>
      </div>
    </div>
  );
}
