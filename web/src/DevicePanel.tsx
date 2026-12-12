import { useState, type FormEvent } from "react";
import { api, errorText, type Device, type DeviceInfo, type Orientation, type Storage, type User } from "./api";
import { ago, deviceState, formatBytes, heldBy, isAdminOf, type TreeIndex, isStaff, updatesHeld } from "./model";
import type { Selection } from "./App";
import { Breadcrumb } from "./NodePanel";
import { DeviceContentCard, useNodeContent } from "./DeviceContent";
import { DeviceTagsCard } from "./SiteTags";
import { CalendarView } from "./Calendar";
import { locale, t } from "./i18n";

interface Props {
  me: User;
  idx: TreeIndex;
  device: Device;
  serverTime: string;
  playerApp?: string;
  onChange: () => Promise<void>;
  onSelect: (s: Selection) => void;
}

export function DevicePanel({ me, idx, device: d, serverTime, playerApp, onChange, onSelect }: Props) {
  const site = d.node_id !== null ? idx.byId.get(d.node_id) : undefined;
  const st = deviceState(d, serverTime);
  const content = useNodeContent(d.status === "active" ? d.node_id : null, serverTime);

  return (
    <section>
      {site && <Breadcrumb idx={idx} node={site} onSelect={onSelect} />}
      {site && (
        <div className="crumbs">
          <button className="link" onClick={() => onSelect({ type: "node", id: site.id })}>{site.name}</button> ›
        </div>
      )}
      <div className="title-row">
        <h2>{d.name || t("Без име")}</h2>
        <span className={"pill state-" + st}><span className={"dot " + st} /> {ago(d.last_seen_at, serverTime)}</span>
      </div>

      <div className="card">
        <h3>{t("Информация")}</h3>
        <dl className="facts">
          <dt>{t("Последна връзка")}</dt><dd>{d.last_seen_at ? new Date(d.last_seen_at).toLocaleString(locale()) : t("никога")}</dd>
          {d.offline_since && <><dt>{t("Офлайн")}</dt><dd className="error-text">{t("не провери в {time}", { time: new Date(d.offline_since).toLocaleString(locale()) })}</dd></>}
          {d.next_check_at && !d.offline_since && <><dt>{t("Следваща проверка")}</dt><dd>{new Date(d.next_check_at).toLocaleString(locale())}</dd></>}
          <dt>IP</dt><dd>{d.last_ip || "—"}</dd>
          {d.player && <><dt>{t("Плейър")}</dt><dd className="mono strong">{d.player}</dd></>}
          {isStaff(me) && <><dt>{t("Програма")}</dt><dd className="mono small">{d.user_agent || "—"}</dd></>}
          <dt>{t("Добавено")}</dt><dd>{new Date(d.created_at).toLocaleString(locale())}</dd>
        </dl>
      </div>

      {d.status === "active" && <DeviceContentCard c={content?.get(d.id)} serverTime={serverTime} onSelect={onSelect} />}
      {d.status === "active" && d.node_id !== null && <CalendarView nodeId={d.node_id} deviceId={d.id} onSelect={onSelect} />}

      {d.info && <Hardware info={d.info} chosen={d.storage ?? ""} playerApp={playerApp} staff={isStaff(me)} held={updatesHeld(idx, d)} />}

      {site && d.status === "active" && (
        <DeviceTagsCard d={d} site={site} idx={idx} admin={isStaff(me) || isAdminOf(me, site, idx)} onChange={onChange} />
      )}

      {isStaff(me) || (site && isAdminOf(me, site, idx)) ? <DeviceSettings d={d} me={me} idx={idx} onChange={onChange} onSelect={onSelect} /> : (
        <p className="muted">{t("Настройките на устройството се управляват от оператора на системата.")}</p>
      )}
    </section>
  );
}

function Hardware({ info: i, chosen, playerApp, staff, held }: { info: DeviceInfo; chosen: Storage; playerApp?: string; staff: boolean; held: boolean }) {
  const behind = !!playerApp && !!i.app && i.app !== playerApp;
  const days = Math.floor(i.uptime_s / 86400);
  const hours = Math.floor((i.uptime_s % 86400) / 3600);
  return (
    <div className="card">
      <h3>{t("Устройство")}</h3>
      <dl className="facts">
        {staff && <><dt>{t("Хардуер")}</dt><dd>{[i.manufacturer, i.model].filter(Boolean).join(" ") || "—"} <span className="muted small">({t("вижда се само от вас")})</span></dd></>}
        {i.tv && <><dt>{t("Вид")}</dt><dd>{t("телевизор")}</dd></>}
        <dt>Android</dt><dd>{i.android || "—"}</dd>
        <dt>{t("Екран")}</dt><dd>{i.screen_w && i.screen_h ? `${i.screen_w}×${i.screen_h}, ${i.screen_w >= i.screen_h ? t("хоризонтален") : t("вертикален")}` : "—"}</dd>
        <dt>{t("Видео до")}</dt><dd>{i.video_max_w ? `${i.video_max_w}×${i.video_max_h}${i.hevc ? t(", и H.265") : t(", само H.264")}` : "—"}</dd>
        <dt>{t("Свободно място")}</dt><dd>{i.total_bytes ? t("{free} от {total}", { free: formatBytes(i.free_bytes), total: formatBytes(i.total_bytes) }) : "—"}
          {i.storage === "internal" && <span className="muted small"> · {t("рекламите са тук")}</span>}</dd>
        {i.ext_total_bytes ? <><dt>{t("Външна памет")}</dt><dd>{t("{free} от {total}", { free: formatBytes(i.ext_free_bytes ?? 0), total: formatBytes(i.ext_total_bytes) })}
          {i.storage === "external" && <span className="muted small"> · {t("рекламите са тук")}</span>}</dd></> : null}
        {chosen === "external" && i.storage === "internal" && <><dt>{t("Външна памет")}</dt>
          <dd className="danger">⚠ {t("Избрана е външна памет, но устройството не я вижда: рекламите са в паметта на телевизора.")}</dd></>}
        <dt>{t("Локален IP")}</dt><dd>{i.local_ip || "—"}</dd>
        <dt>{t("Работи от")}</dt><dd>{i.uptime_s ? (days ? t("{days} дни {hours} ч", { days, hours }) : t("{hours} ч", { hours })) : "—"}</dd>
        <dt>{t("Версия")}</dt><dd>Marquee Player {i.app}
          {playerApp && (behind
            ? held
              ? <span className="muted"> · {t("на хъба е {version}, обновяването е спряно", { version: playerApp })}</span>
              : <> <span className="tag warn">{t("на хъба е {version}, ще се обнови", { version: playerApp })}</span></>
            : <span className="muted"> · {t("актуална")}</span>)}</dd>
        <dt>{t("Обновяване")}</dt><dd>{held ? t("Спряно от оператора") : i.installs === false
          ? <span className="tag warn">{t("Няма разрешение „Инсталиране на неизвестни приложения“: обновленията няма да минат")}</span>
          : i.owner ? t("Автоматично, без потвърждение") : t("Автоматично, с потвърждение на екрана")}</dd>
        {i.autostart !== undefined && <>
          <dt>{t("Автоматичен старт")}</dt><dd>{i.autostart
            ? t("Да")
            : <span className="tag warn">{t("Няма разрешение „Показване върху други приложения“: няма да тръгва сам при включване и след обновяване")}</span>}</dd>
        </>}
      </dl>
    </div>
  );
}

/** The operator keeps this one screen on its player version. */
function HoldCard({ d, idx, patch }: { d: Device; idx: TreeIndex; patch: (body: Record<string, unknown>, ok: string) => Promise<void> }) {
  const site = d.node_id !== null ? idx.byId.get(d.node_id) : undefined;
  const above = site ? heldBy(idx, site) : undefined;
  return (
    <div className="card">
      <h3>{t("Обновяване на плейъра")}</h3>
      {above ? (
        <p>{t("Спряно е за целия „{name}“: екраните тук остават на версията си.", { name: above.name })}</p>
      ) : (
        <label className="radio">
          <input type="checkbox" checked={!!d.hold_updates}
            onChange={(e) => patch({ hold_updates: e.target.checked }, e.target.checked ? t("Обновленията за екрана са спрени.") : t("Обновленията за екрана са пуснати."))} />
          {t("Спри обновленията на Marquee Player за този екран")}
        </label>
      )}
      <p className="muted small">{t("Екраните остават на версията, която имат, и не показват съобщение за обновяване; кампаниите и файловете идват както досега. Махнете отметката, когато искате да се обновят.")}</p>
    </div>
  );
}

/** The operator's people set everything; the client's admins name the
 *  screen, move it between the sites they admin and remove it. */
const orientations: [Orientation, string][] = [
  ["", "Както е в Android"],
  ["landscape", "Хоризонтално (заключено)"],
  ["portrait", "Вертикално (заключено)"],
  ["rotate90", "Завъртяно на 90° по часовника"],
  ["rotate270", "Завъртяно на 90° обратно на часовника"],
  ["rotate180", "Обърнато (180°)"],
];

function DeviceSettings({ d, me, idx, onChange, onSelect }: {
  d: Device; me: User; idx: TreeIndex; onChange: () => Promise<void>; onSelect: (s: Selection) => void;
}) {
  const staff = isStaff(me);
  const sites = staff ? idx.sites() : idx.sites().filter((s) => isAdminOf(me, s, idx));
  const [name, setName] = useState(d.name);
  const [siteId, setSiteId] = useState(d.node_id ?? 0);
  const [orientation, setOrientation] = useState<Orientation>(d.orientation ?? "");
  const [storage, setStorage] = useState<Storage>(d.storage ?? "");
  const [authMode, setAuthMode] = useState(d.auth_mode);
  const [authUser, setAuthUser] = useState(d.auth_user);
  const [authPassword, setAuthPassword] = useState("");
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");

  async function patch(body: Record<string, unknown>, ok: string) {
    setError("");
    setMsg("");
    try {
      await api("PATCH", `/api/devices/${d.id}`, body);
      await onChange();
      setMsg(ok);
    } catch (e) {
      setError(errorText(e));
    }
  }

  async function remove() {
    if (!confirm(t("Устройството изчезва от списъка и спира да получава съдържание. Плейърът може да се свърже отново с нов код. Продължаваме?"))) return;
    setError("");
    setMsg("");
    try {
      await api("DELETE", `/api/devices/${d.id}`);
      if (d.node_id !== null) onSelect({ type: "node", id: d.node_id });
      await onChange();
    } catch (e) {
      setError(errorText(e));
    }
  }

  function save(e: FormEvent) {
    e.preventDefault();
    if (authMode === "basic" && !d.has_password && !authPassword) {
      setError(t("За режим с парола задайте парола."));
      return;
    }
    const body: Record<string, unknown> = staff ? { name, site_id: siteId, auth_mode: authMode, auth_user: authUser } : { name, site_id: siteId };
    if (d.info) body.orientation = orientation;
    if (d.info) body.storage = storage;
    if (staff && authPassword) body.auth_password = authPassword;
    patch(body, t("Запазено.")).then(() => setAuthPassword(""));
  }

  return (
    <>
      <form className="card form" onSubmit={save}>
        <h3>{t("Настройки")}</h3>
        <div className="grid2">
          <label>{t("Име")}<input value={name} onChange={(e) => setName(e.target.value)} /></label>
          <label>{t("Обект")}
            <select value={siteId} onChange={(e) => setSiteId(Number(e.target.value))}>
              {sites.map((s) => <option key={s.id} value={s.id}>{idx.label(s)}</option>)}
            </select>
          </label>
        </div>
        {d.info && (
          <label>{t("Ориентация на екрана")}
            <select value={orientation} onChange={(e) => setOrientation(e.target.value as Orientation)}>
              {orientations.map(([v, label]) => <option key={v} value={v}>{t(label)}</option>)}
            </select>
            <span className="muted small">{t("Телевизор, монтиран на една страна, с вертикално съдържание: „Завъртяно на 90°“. Таблет на стойка: заключете „Вертикално“ или „Хоризонтално“, за да не се върти. Нужен е Marquee Player 0.16 или по-нов.")}</span>
          </label>
        )}
        {d.info && (
          <label>{t("Къде се пазят рекламите")}
            <select value={storage} onChange={(e) => setStorage(e.target.value as Storage)}>
              <option value="">{t("Памет на телевизора")}</option>
              <option value="external" disabled={!d.info.ext_total_bytes && storage !== "external"}>{t("Външна памет (флашка или SD карта)")}</option>
            </select>
            <span className="muted small">{d.info.ext_total_bytes
              ? t("Старото съдържание се върти, докато всичко се пренесе; после копията от другата памет се трият. Махнат ли флашката, плейърът минава на паметта на телевизора.")
              : t("Устройството не вижда флашка или SD карта. Поставете я и изчакайте минута. Нужен е Marquee Player 0.17 или по-нов.")}</span>
          </label>
        )}
        {staff && !d.info && <fieldset>
          <legend>{t("Достъп на плейъра")}</legend>
          <label className="radio"><input type="radio" checked={authMode === "link"} onChange={() => setAuthMode("link")} />
            {t("Само таен линк")}</label>
          <label className="radio"><input type="radio" checked={authMode === "basic"} onChange={() => setAuthMode("basic")} />
            {t("Таен линк + потребител/парола")}</label>
          {authMode === "basic" && (
            <div className="grid2">
              <label>{t("Потребител")}<input value={authUser} onChange={(e) => setAuthUser(e.target.value)} required /></label>
              <label>{d.has_password ? t("Нова парола (по желание)") : t("Парола")}
                <input type="password" autoComplete="new-password" value={authPassword} onChange={(e) => setAuthPassword(e.target.value)} minLength={10} />
              </label>
            </div>
          )}
          <p className="muted small">{t("Режимът с парола важи за личния линк. Не всички плейъри го поддържат.")}</p>
        </fieldset>}
        {error && <div className="error">{error}</div>}
        {msg && <div className="ok">{msg}</div>}
        <div className="buttons">
          <button className="primary">{t("Запази")}</button>
          <button type="button" className="ghost danger" onClick={remove}>{t("Премахни устройството")}</button>
        </div>
      </form>

      {staff && d.info && <HoldCard d={d} idx={idx} patch={patch} />}

      {staff && <div className="card">
        {d.info ? <h3>{t("Достъп")}</h3> : <>
        <h3>{t("Личен линк")}</h3>
        <div className="copy-row">
          <code className="mono">{d.url}</code>
          <button className="ghost" onClick={() => navigator.clipboard.writeText(d.url ?? "")}>{t("Копирай")}</button>
        </div>
        <p className="muted small">
          {t("Плейърите могат да ползват и общия адрес")} <code>{(d.url ?? "").replace(/\/d\/[^/]+\/index\.smil$/, "/p/index.smil")}</code>:{" "}
          {t("тогава се разпознават по UUID. Адресът на хъба се сменя от Настройки.")}
        </p>
        </>}
        <div className="buttons">
          {!d.info && <button className="ghost" onClick={() => confirm(t("Старият линк спира да работи веднага. Продължаваме?")) &&
            patch({ rotate_token: true }, t("Нов линк е генериран."))}>{t("Генерирай нов линк")}</button>}
          {d.status === "blocked" ? (
            <button className="ghost" onClick={() => patch({ status: "active" }, t("Устройството е активирано."))}>{t("Активирай")}</button>
          ) : (
            <button className="ghost danger" onClick={() => confirm(t("Блокираното устройство спира да получава съдържание. Продължаваме?")) &&
              patch({ status: "blocked" }, t("Устройството е блокирано."))}>{t("Блокирай")}</button>
          )}
        </div>
      </div>}
    </>
  );
}
