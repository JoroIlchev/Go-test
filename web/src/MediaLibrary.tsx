import { useCallback, useEffect, useRef, useState, type DragEvent } from "react";
import { api, Canceled, errorText, uploadFile, type Media, type NodePrep, type Prep, type TreeNode, type User } from "./api";
import { can, formatBytes, formatDuration, type TreeIndex } from "./model";
import { PrepFields, prepSummary } from "./PrepFields";
import { SlideshowDialog } from "./SlideshowDialog";
import { BoardDialog } from "./BoardDialog";
import { locale, t } from "./i18n";
import { warningText } from "./mediaText";

interface Props {
  me: User;
  idx: TreeIndex;
  node: TreeNode;
}

interface Upload {
  key: number;
  name: string;
  size: number;
  progress: number;
  error?: string;
  done?: boolean;
  cancel: AbortController;
}

// A ZIP is unpacked on the hub: Canva and other design tools download multi-page designs as one.
const ACCEPT = ".jpg,.jpeg,.png,.gif,.webp,.mp4,.m4v,.mov,.webm,.mkv,.avi,.mp3,.m4a,.aac,.ogg,.wav,.zip";
type KindFilter = "all" | "image" | "video" | "audio";
const kindLabel = { image: "Снимка", video: "Видео", audio: "Аудио" }; // translated where shown

/** "~3 мин" for an estimate in seconds. */
function eta(s?: number) {
  if (!s) return "";
  if (s < 60) return " · " + t("под 1 мин");
  if (s < 3600) return " · ~" + t("{n} мин", { n: Math.round(s / 60) });
  return " · ~" + t("{h} ч {m} мин", { h: Math.floor(s / 3600), m: Math.round((s % 3600) / 60) });
}

/** What the hub is doing to a file still processing. */
function processingLabel(m: Media) {
  if (m.step === "queued") {
    return m.position ? t("На опашка, № {n}", { n: m.position }) + eta(m.eta_s) : t("На опашка…");
  }
  if (m.step === "convert") {
    return (m.progress ? t("Конвертиране… {p}%", { p: Math.floor(m.progress * 100) }) : t("Конвертиране…")) + eta(m.eta_s);
  }
  return t("Проверка…");
}

export function MediaLibrary({ me, idx, node }: Props) {
  // Uploads go as high up as the user may put them, so the whole client can
  // use the file; the user can pick a lower node instead.
  const uploadTargets = idx.chain(node).filter((n) => can(me, n, idx, "create"));
  const canUpload = uploadTargets.length > 0;
  const [targetId, setTargetId] = useState(uploadTargets[0]?.id ?? node.id);
  const target = uploadTargets.find((n) => n.id === targetId) ?? node;
  const [items, setItems] = useState<Media[]>([]);
  const [ffmpeg, setFfmpeg] = useState(true);
  const [uploads, setUploads] = useState<Upload[]>([]);
  const [drag, setDrag] = useState(false);
  const [filter, setFilter] = useState<KindFilter>("all");
  const [onlyHere, setOnlyHere] = useState(false);
  const [unused, setUnused] = useState(false);
  const [query, setQuery] = useState("");
  const [preview, setPreview] = useState<Media | null>(null);
  const [slideshow, setSlideshow] = useState(false);
  // A board being made (true) or edited (the item).
  const [board, setBoard] = useState<Media | boolean>(false);
  const [error, setError] = useState("");
  const [prepInfo, setPrepInfo] = useState<NodePrep | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const keyRef = useRef(0);
  // Heavy videos waiting for "upload anyway", with what is heavy about them.
  const [heavy, setHeavy] = useState<{ files: File[]; replaces?: Media; notes: string[] } | null>(null);
  // Files that finished processing while the page was open.
  const [finished, setFinished] = useState<{ name: string; ok: boolean }[]>([]);
  const statusRef = useRef(new Map<number, Media["status"]>());

  const load = useCallback(async () => {
    try {
      const res = await api<{ items: Media[]; ffmpeg: boolean }>("GET", `/api/media?node_id=${node.id}`);
      // What was being processed and is done now: say so, and outside the
      // tab too when the browser lets us.
      const before = statusRef.current;
      const done = res.items.filter((m) => before.get(m.id) === "processing" && m.status !== "processing");
      // A new version takes the old one's place: its own item just goes.
      const replaced = [...before.entries()].filter(([id, st]) => st === "processing" && !res.items.some((m) => m.id === id));
      statusRef.current = new Map(res.items.map((m) => [m.id, m.status]));
      if (done.length || replaced.length) {
        const news = [...done.map((m) => ({ name: m.name, ok: m.status === "ready" })), ...replaced.map(() => ({ name: t("новата версия"), ok: true }))];
        setFinished((f) => [...f, ...news]);
        notify(news);
      }
      setItems(res.items);
      setFfmpeg(res.ffmpeg);
    } catch (e) {
      setError(errorText(e));
    }
  }, [node.id]);

  useEffect(() => { load(); }, [load]);
  // The processing choice is kept on the hub per client or site and applies
  // to every upload below it, whoever uploads.
  useEffect(() => {
    api<NodePrep>("GET", `/api/nodes/${target.id}/prep`).then(setPrepInfo).catch((e) => setError(errorText(e)));
  }, [target.id]);

  async function savePrep(p: Prep | null) {
    setError("");
    try {
      setPrepInfo(await api<NodePrep>("PUT", `/api/nodes/${target.id}/prep`, { prep: p }));
    } catch (e) {
      setError(errorText(e));
    }
  }
  const prep = prepInfo?.effective;
  function changePrep(p: Partial<Prep>) {
    if (prep) savePrep({ ...prep, ...p });
  }
  let prepFrom = t("по подразбиране за хъба");
  if (prepInfo?.own) prepFrom = t("зададено тук");
  else if (prepInfo?.from_name) prepFrom = t("наследено от „{name}“", { name: prepInfo.from_name });

  // Poll while the server is still probing or converting something.
  const busy = items.some((m) => m.status === "processing");
  useEffect(() => {
    if (!busy) return;
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [busy, load]);

  async function uploadAll(files: File[], replaces?: Media, checked = false) {
    if (!checked) {
      const notes = (await Promise.all(files.map(heavyNote))).filter((n): n is string => !!n);
      if (notes.length) {
        setHeavy({ files, replaces, notes });
        return;
      }
    }
    setHeavy(null);
    askToNotify(files);
    const queued = files.map((f) => ({ key: ++keyRef.current, name: f.name, size: f.size, progress: 0, cancel: new AbortController() }));
    setUploads((u) => [...queued, ...u]);
    const patch = (key: number, p: Partial<Upload>) => setUploads((u) => u.map((x) => (x.key === key ? { ...x, ...p } : x)));
    // One at a time: steady progress and no saturating a shop's upload link.
    for (let i = 0; i < files.length; i++) {
      const { key, cancel } = queued[i];
      try {
        const res = replaces
          ? await uploadFile(replaces.node_id, files[i], (progress) => patch(key, { progress }), undefined, cancel.signal, replaces.id)
          : await uploadFile(target.id, files[i], (progress) => patch(key, { progress }), undefined, cancel.signal);
        if (res.error) patch(key, { error: errorText(new Error(res.error)), done: true });
        else patch(key, { progress: 1, done: true });
      } catch (e) {
        if (e instanceof Canceled) continue; // its row is already gone; nothing reached the library
        patch(key, { error: errorText(e), done: true });
      }
      await load();
    }
    // Drop finished rows after a moment; keep failures visible.
    setTimeout(() => setUploads((u) => u.filter((x) => !x.done || x.error)), 4000);
  }

  function onDrop(e: DragEvent) {
    e.preventDefault();
    setDrag(false);
    if (canUpload && e.dataTransfer.files.length) uploadAll([...e.dataTransfer.files]);
  }

  async function act(fn: () => Promise<unknown>) {
    setError("");
    try {
      await fn();
      await load();
    } catch (e) {
      setError(errorText(e));
    }
  }

  // The nodes above a file it may be moved up to.
  const movesTo = (m: Media): TreeNode[] => {
    const owner = idx.byId.get(m.node_id);
    if (!owner || !m.can_edit) return [];
    return idx.chain(owner).slice(0, -1).filter((n) => can(me, n, idx, "create"));
  };

  const q = query.trim().toLowerCase();
  const shown = items.filter((m) =>
    (filter === "all" || m.kind === filter) &&
    (!onlyHere || m.node_id === node.id) &&
    (!unused || (m.uses === 0 && m.status !== "processing")) &&
    (!q || m.name.toLowerCase().includes(q)));
  const totalSize = items.filter((m) => m.node_id === node.id).reduce((s, m) => s + m.size, 0);

  return (
    <div className="media-lib" onDragOver={(e) => { e.preventDefault(); if (canUpload) setDrag(true); }}
      onDragLeave={(e) => { if (e.currentTarget === e.target) setDrag(false); }} onDrop={onDrop}>
      {uploadTargets.length > 1 && (
        <label className="upload-target">
          <span>{t("Качване в")}</span>
          <select value={target.id} onChange={(e) => setTargetId(Number(e.target.value))}>
            {uploadTargets.map((n) => <option key={n.id} value={n.id}>{idx.label(n)}</option>)}
          </select>
          <span className="muted small">{target.id === uploadTargets[0].id
            ? t("най-горе: файлът се вижда навсякъде в „{name}“", { name: target.name })
            : t("файлът се вижда само в „{name}“ и под него", { name: target.name })}</span>
        </label>
      )}
      {canUpload && (
        <div className={"dropzone" + (drag ? " over" : "")} onClick={() => inputRef.current?.click()}
          role="button" tabIndex={0} onKeyDown={(e) => e.key === "Enter" && inputRef.current?.click()}>
          <strong>{t("Пуснете файлове тук")}</strong> {t("или натиснете за избор")}
          <span className="muted small">{t("Снимки (JPG, PNG, GIF), видео (MP4, MOV…) и аудио (MP3, AAC). Качват се в „{name}“ и се виждат от всичко под него.", { name: target.name })}
            {" "}{t("Дизайн от Canva с много страници: Сподели → Изтегли → PNG, всички страници — пуснете получения ZIP тук и страниците влизат подред.")}</span>
          <input ref={inputRef} type="file" multiple accept={ACCEPT} hidden
            onChange={(e) => { if (e.target.files?.length) uploadAll([...e.target.files]); e.target.value = ""; }} />
        </div>
      )}
      {canUpload && ffmpeg && prep && (
        <details className="prep">
          <summary>
            ⚙ {t("Обработка при качване:")} <strong>{prepSummary(prep)}</strong>
            <span className="muted small"> — {prepFrom}</span>
          </summary>
          <p className="muted small">
            {t("Важи за всички следващи файлове, качени в „{name}“ и под него, от всеки потребител. Качените вече файлове не се променят — смалената снимка не може да се върне, затова за кампания с оригинали изберете „Без смаляване“ преди качването.", { name: target.name })}
          </p>
          {prepInfo?.can_edit ? (
            <>
              <PrepFields value={prep} onChange={changePrep} />
              {prepInfo.own && (
                <p><button className="ghost" onClick={() => savePrep(null)}>
                  {target.parent_id ? t("Наследи отгоре") : t("Върни по подразбиране")}
                </button></p>
              )}
            </>
          ) : (
            <p className="muted small">{t("Променя се от администратор на клиента.")}</p>
          )}
        </details>
      )}
      {!ffmpeg && <div className="notice">{t("На сървъра няма ffmpeg: видеата се качват, но не се проверяват и нямат миниатюри.")}</div>}

      {heavy && (
        <div className="notice warn-box">
          <strong>{t("Тежко видео")}</strong>
          <ul>{heavy.notes.map((n, i) => <li key={i}>{n}</li>)}</ul>
          <p className="small">{t("Всеки екран тегли файла сам, през интернета на обекта: голямо видео се тегли дълго, а на слаб Wi‑Fi може и да не стигне. Хъбът ще го конвертира, но и това отнема време. По-добре е да го изнесете наново във Full HD (1920×1080), H.264, около 5 Mbit/s — излиза няколко пъти по-малко и изглежда същото на екрана.")}</p>
          <div className="inline-form">
            <button className="primary" onClick={() => uploadAll(heavy.files, heavy.replaces, true)}>{t("Качи все пак")}</button>
            <button className="ghost" onClick={() => setHeavy(null)}>{t("Отказ")}</button>
          </div>
        </div>
      )}
      {finished.length > 0 && (
        <div className="notice done-box">
          {finished.map((f, i) => (
            <span key={i} className={f.ok ? "ok" : "danger"}>{f.ok ? "✓ " + t("Готово: „{name}“", { name: f.name }) : "✕ " + t("Неуспешно: „{name}“", { name: f.name })}</span>
          ))}
          <button className="ghost icon" aria-label={t("Затвори")} onClick={() => setFinished([])}>✕</button>
        </div>
      )}
      {uploads.length > 0 && (
        <ul className="uploads">
          {uploads.map((u) => (
            <li key={u.key}>
              <span className="name">{u.name}</span>
              <span className="muted small">{formatBytes(u.size)}</span>
              {u.error ? <span className="error small">{u.error}</span> : (
                <span className="bar"><span style={{ width: `${Math.round(u.progress * 100)}%` }} /></span>
              )}
              {u.done && !u.error && <span className="ok small">✓</span>}
              {!u.done && (
                <button className="link small danger" title={t("Спира качването на този файл")}
                  onClick={() => { u.cancel.abort(); setUploads((all) => all.filter((x) => x.key !== u.key)); }}>{t("Отказ")}</button>
              )}
            </li>
          ))}
        </ul>
      )}

      <div className="toolbar">
        <div className="seg">
          {(["all", "image", "video", "audio"] as KindFilter[]).map((k) => (
            <button key={k} className={filter === k ? "on" : ""} onClick={() => setFilter(k)}>
              {k === "all" ? t("Всички") : t(kindLabel[k])}
            </button>
          ))}
        </div>
        <input className="search" placeholder={t("Търсене…")} value={query} onChange={(e) => setQuery(e.target.value)} />
        <label className="check small"><input type="checkbox" checked={onlyHere} onChange={(e) => setOnlyHere(e.target.checked)} /> {t("само от това звено")}</label>
        <label className="check small" title={t("Файлове, които никоя кампания не ползва, дори в стара версия: могат да се изтрият")}>
          <input type="checkbox" checked={unused} onChange={(e) => setUnused(e.target.checked)} /> {t("само неизползвани")}</label>
        <span className="spacer" />
        {canUpload && ffmpeg && <button className="ghost" onClick={() => setBoard(true)}>📋 {t("Табло с текст")}</button>}
        {canUpload && ffmpeg && <button className="ghost" onClick={() => setSlideshow(true)}>🎬 {t("Видео от снимки")}</button>}
        <span className="muted small">{t("{n} файла · {size} тук", { n: items.length, size: formatBytes(totalSize) })}</span>
      </div>
      {error && <div className="error">{error}</div>}

      {shown.length === 0 ? <p className="muted">{items.length === 0 ? t("Още няма качени файлове.") : t("Нищо не отговаря на филтъра.")}</p> : (
        <div className="media-grid">
          {shown.map((m) => (
            <MediaCard key={m.id} m={m} inherited={m.node_id !== node.id} onPreview={() => setPreview(m)}
              onRename={() => {
                const name = prompt(t("Ново име"), m.name);
                if (name && name !== m.name) act(() => api("PATCH", `/api/media/${m.id}`, { name }));
              }}
              onDelete={() => confirm(t("Да изтрия ли „{name}“?", { name: m.name })) && act(() => api("DELETE", `/api/media/${m.id}`))}
              onConvert={() => act(() => api("POST", `/api/media/${m.id}/convert`))}
              ups={movesTo(m)} label={(n) => idx.label(n)}
              onMove={(to) => act(() => api("POST", `/api/media/${m.id}/move`, { node_id: to.id }))}
              onEditBoard={ffmpeg ? () => setBoard(m) : undefined}
              onReplace={(f) => uploadAll([f], m)} />
          ))}
        </div>
      )}

      {preview && <Preview m={preview} onClose={() => setPreview(null)} />}
      {slideshow && (
        // Only what is owned here or above can go into a video that lives here.
        <SlideshowDialog nodeId={node.id} library={items.filter((m) => idx.chain(node).some((n) => n.id === m.node_id))}
          onClose={() => setSlideshow(false)}
          onCreated={() => { setSlideshow(false); load(); }} />
      )}
      {board && (
        <BoardDialog nodeId={node.id} library={items.filter((m) => idx.chain(node).some((n) => n.id === m.node_id))}
          edit={typeof board === "boolean" ? undefined : board}
          onClose={() => setBoard(false)}
          onSaved={() => { setBoard(false); load(); }} />
      )}
    </div>
  );
}

// Over these an upload is called heavy: about a 4K screen, the size every
// screen takes a long time to fetch on a shop's network, and a bitrate no
// sign needs.
const HEAVY_BYTES = 400 * 1024 * 1024;
const HEAVY_BITS_PER_S = 15_000_000;
const GOOD_BITS_PER_S = 5_000_000;

/** What the browser can read of a video before it is sent: its picture size
 *  and length; null when it cannot play the file (some MOV, MKV, AVI). */
function probeVideo(file: File): Promise<{ w: number; h: number; s: number } | null> {
  return new Promise((resolve) => {
    const v = document.createElement("video");
    const url = URL.createObjectURL(file);
    const done = (r: { w: number; h: number; s: number } | null) => { URL.revokeObjectURL(url); resolve(r); };
    const timer = setTimeout(() => done(null), 5000);
    v.preload = "metadata";
    v.onloadedmetadata = () => { clearTimeout(timer); done({ w: v.videoWidth, h: v.videoHeight, s: v.duration }); };
    v.onerror = () => { clearTimeout(timer); done(null); };
    v.src = url;
  });
}

/** Why a file is heavy for the screens, in a line; null when it is not. */
async function heavyNote(file: File): Promise<string | null> {
  if (!file.type.startsWith("video/") && !/\.(mp4|mov|m4v|webm|mkv|avi)$/i.test(file.name)) return null;
  const info = await probeVideo(file);
  const mb = Math.round(file.size / (1024 * 1024));
  const parts: string[] = [];
  let heavy = file.size > HEAVY_BYTES;
  if (info && info.w > 0) {
    parts.push(`${info.w}×${info.h}`);
    if (Math.max(info.w, info.h) > 1920) heavy = true;
  }
  if (info && isFinite(info.s) && info.s > 0) {
    parts.push(formatDuration(info.s * 1000));
    const bps = (file.size * 8) / info.s;
    parts.push(`~${(bps / 1e6).toFixed(1)} Mbit/s`);
    if (bps > HEAVY_BITS_PER_S) heavy = true;
  }
  if (!heavy) return null;
  let line = t("„{name}“: {size}", { name: file.name, size: formatBytes(file.size) }) + (parts.length ? " (" + parts.join(", ") + ")" : "");
  if (info && isFinite(info.s) && info.s > 0) {
    const good = Math.max(1, Math.round((info.s * GOOD_BITS_PER_S) / 8 / (1024 * 1024)));
    if (good < mb) line += " — " + t("във Full HD при 5 Mbit/s би бил около {size} MB", { size: good });
  }
  return line;
}

/** Asks once, while the user is uploading a video, whether the browser may
 *  tell them when processing is done even with the tab in the background. */
function askToNotify(files: File[]) {
  try {
    if ("Notification" in window && Notification.permission === "default" && files.some((f) => f.type.startsWith("video/"))) {
      Notification.requestPermission().catch(() => {});
    }
  } catch {
    /* no notifications here */
  }
}

function notify(news: { name: string; ok: boolean }[]) {
  try {
    if (!document.hidden || !("Notification" in window) || Notification.permission !== "granted") return;
    const body = news.map((n) => (n.ok ? "✓ " : "✕ ") + n.name).join("\n");
    new Notification(t("marquee: обработката свърши"), { body });
  } catch {
    /* no notifications here */
  }
}

function MediaCard({ m, inherited, onPreview, onRename, onDelete, onConvert, onEditBoard, ups, label, onMove, onReplace }: {
  m: Media; inherited: boolean; onPreview: () => void; onRename: () => void; onDelete: () => void; onConvert: () => void;
  onEditBoard?: () => void; ups: TreeNode[]; label: (n: TreeNode) => string; onMove: (to: TreeNode) => void;
  onReplace: (f: File) => void;
}) {
  const [usage, setUsage] = useState<{ campaigns: { campaign_id: number; name: string; current: boolean }[]; hidden: number } | null>(null);
  const showUsage = () => usage ? setUsage(null) : api<typeof usage>("GET", `/api/media/${m.id}/usage`).then(setUsage).catch(() => {});
  const accept = m.kind === "image" ? "image/*" : m.kind === "video" ? "video/*" : "audio/*";
  const [open, setOpen] = useState(false);
  const [moving, setMoving] = useState(false);
  const [moveTo, setMoveTo] = useState(0);
  const dest = ups.find((n) => n.id === moveTo) ?? ups[0]; // the top one unless another is picked
  const errors = m.warnings.filter((w) => w.level === "error");
  // "info" notes say what processing did (shrunk, converted); they are no problem.
  const problems = m.warnings.filter((w) => w.level !== "info");
  const notes = m.warnings.length - problems.length;
  const meta = [
    m.width > 0 && `${m.width}×${m.height}`,
    m.duration_ms > 0 && formatDuration(m.duration_ms),
    m.size > 0 && formatBytes(m.size),
  ].filter(Boolean).join(" · ");

  return (
    <div className={"media-card" + (m.status === "failed" ? " failed" : "")}>
      <button className="thumb" onClick={onPreview} disabled={m.status !== "ready"} title={t("Преглед")}>
        {m.has_thumb ? <img src={`/api/media/${m.id}/thumb?v=${m.sha256.slice(0, 12)}`} alt="" loading="lazy" /> : (
          <span className="thumb-icon">{m.kind === "audio" ? "♪" : m.kind === "video" ? "▶" : "▣"}</span>
        )}
        <span className="kind-tag">{t(kindLabel[m.kind])}</span>
        {m.kind === "video" && m.duration_ms > 0 && <span className="dur-tag">{formatDuration(m.duration_ms)}</span>}
      </button>
      <div className="media-body">
        <div className="media-name" title={m.name}>{m.name}</div>
        <div className="muted small">{meta || " "}</div>
        {inherited && <div className="muted small">{t("от „{name}“", { name: m.owner_name })}</div>}
        {m.replaces_name && <div className="small"><span className="tag busy">{t("нова версия на „{name}“", { name: m.replaces_name })}</span></div>}
        {m.status === "ready" && (
          <button className="link small" onClick={showUsage} title={t("Кои кампании го ползват")}>
            {m.uses === 0 ? t("не се ползва") : m.uses === 1 ? t("в 1 кампания") : t("в {n} кампании", { n: m.uses })}
          </button>
        )}
        {usage && (
          <ul className="usage small">
            {usage.campaigns.map((c) => (
              <li key={c.campaign_id}><a href={`#/campaign/${c.campaign_id}`}>{c.name}</a>{!c.current && <span className="muted"> · {t("само в стара версия")}</span>}</li>
            ))}
            {usage.hidden > 0 && <li className="muted">{t("и {n} в звена, които не виждате", { n: usage.hidden })}</li>}
          </ul>
        )}
        <div className="status-row">
          {m.status === "processing" && <span className="tag busy">{processingLabel(m)}</span>}
          {m.status === "failed" && <span className="tag bad" title={m.error}>{t("Грешка")}</span>}
          {m.status === "ready" && problems.length === 0 && <span className="tag good">✓ {t("Съвместимо")}</span>}
          {m.status === "ready" && problems.length > 0 && (
            <button className={"tag " + (errors.length ? "bad" : "warn")} onClick={() => setOpen(!open)}>
              {errors.length ? "✕ " + t("Няма да тръгне") : "⚠ " + t("Внимание")} ({problems.length})
            </button>
          )}
          {m.status === "ready" && notes > 0 && (
            <button className="tag" onClick={() => setOpen(!open)} title={t("Какво направи хъбът с файла")}>ⓘ {t("Обработен")}</button>
          )}
        </div>
        {m.status === "failed" && <div className="error small">{m.error}</div>}
        {open && (
          <ul className="warnings">
            {m.warnings.map((w) => <li key={w.code} className={w.level}>{warningText(w)}</li>)}
          </ul>
        )}
        <div className="card-actions">
          {m.convertible && <button className="primary small-btn" onClick={onConvert}>{t("Конвертирай за Android")}</button>}
          {m.is_board && m.can_edit && m.status === "ready" && onEditBoard && <button className="link small" onClick={onEditBoard}>{t("Редактирай таблото")}</button>}
          {m.can_edit && <button className="link small" onClick={onRename}>{t("Преименувай")}</button>}
          {m.replaceable && (
            <label className="link small file-link" title={t("Качете нов файл на мястото на този: кампаниите, които го ползват, показват новия без ново публикуване")}>
              {t("Замени файла")}
              <input type="file" accept={accept} hidden onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ""; if (f) onReplace(f); }} />
            </label>
          )}
          {ups.length > 0 && !moving && (
            <button className="link small" title={t("Файлът става достъпен за всичко под новото звено")} onClick={() => setMoving(true)}>{t("Премести по-нагоре")}</button>
          )}
          {m.can_edit && <button className="link small danger" onClick={onDelete}>{m.status === "processing" ? t("Спри и изтрий") : t("Изтрий")}</button>}
        </div>
        {moving && (
          <div className="move-media">
            <select value={dest?.id} onChange={(e) => setMoveTo(Number(e.target.value))}>
              {ups.map((n) => <option key={n.id} value={n.id}>{label(n)}</option>)}
            </select>
            <button className="primary small-btn" onClick={() => { setMoving(false); if (dest) onMove(dest); }}>{t("Премести")}</button>
            <button className="link small" onClick={() => setMoving(false)}>{t("Отказ")}</button>
          </div>
        )}
      </div>
    </div>
  );
}

function Preview({ m, onClose }: { m: Media; onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  const src = `/api/media/${m.id}/file?v=${m.sha256.slice(0, 12)}`;
  return (
    <div className="modal-back" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="title-row">
          <h3>{m.name}</h3>
          <span className="spacer" />
          <a className="ghost btn-link" href={src + "?download"}>{t("Изтегли")}</a>
          <button className="ghost" onClick={onClose}>{t("Затвори")}</button>
        </div>
        <div className="preview-body">
          {m.kind === "image" && <img src={src} alt={m.name} />}
          {m.kind === "video" && <video src={src} controls autoPlay />}
          {m.kind === "audio" && <audio src={src} controls autoPlay />}
        </div>
        <dl className="facts small">
          {m.video_codec && <><dt>{t("Видео")}</dt><dd>{m.video_codec.toUpperCase()} {m.width}×{m.height}{m.fps > 0 && `, ${m.fps.toFixed(0)} fps`}</dd></>}
          {m.audio_codec && <><dt>{t("Аудио")}</dt><dd>{m.audio_codec.toUpperCase()}</dd></>}
          {m.bitrate > 0 && <><dt>{t("Битрейт")}</dt><dd>{(m.bitrate / 1e6).toFixed(1)} Mbps</dd></>}
          <dt>{t("Размер")}</dt><dd>{formatBytes(m.size)}</dd>
          <dt>{t("Качено")}</dt><dd>{new Date(m.created_at).toLocaleString(locale())}</dd>
        </dl>
      </div>
    </div>
  );
}
