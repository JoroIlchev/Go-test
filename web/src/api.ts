import { t } from "./i18n";

export type Kind = "client" | "group" | "site";

export interface Role {
  node_id: number;
  role: "admin" | "editor";
  can_create: boolean;
  can_edit: boolean;
  can_publish: boolean;
  needs_approval: boolean;
}

export interface User {
  id: number;
  email: string;
  name: string;
  is_super: boolean;
  /** Hub staff working the clients below (or all of them). */
  is_manager: boolean;
  all_clients: boolean;
  clients: number[];
  can_billing: boolean;
  can_logs: boolean;
  can_house: boolean; // the operator's own ads
  client_id: number | null;
  active: boolean;
  created_at: string;
  lang?: "bg" | "en";
  roles: Role[];
}

/** A browser the user chose to remember at login. */
export interface TrustedDevice {
  id: number;
  ip: string;
  user_agent: string;
  created_at: string;
  last_used_at: string;
  current: boolean; // the browser asking
}

export interface TreeNode {
  id: number;
  parent_id: number | null;
  client_id: number;
  kind: Kind;
  name: string;
  /** The operator's own ads ("Моята реклама"), super admins only. */
  house?: boolean;
  /** A site's labels, which campaigns can aim at. */
  tags?: string[];
  /** The operator keeps the players under it on their version. */
  hold_updates?: boolean;
}

/** A screen's campaigns for now, today and tomorrow, and whether it got them. */
export type DownloadError = "no_space" | "network" | "hub" | "checksum";

export interface DeviceContent {
  device_id: number;
  campaigns: { id?: number; name?: string; number: number; house?: boolean; received: boolean }[];
  /** When the screen last got new content. */
  served_at?: string;
  /** Files the player has downloaded; absent from other players. */
  /** Bytes and the last failure's reason come from Marquee Player 0.17 and later. */
  files?: { ready: number; total: number; done_bytes?: number; total_bytes?: number; error?: DownloadError };
  /** The media library's name of the file the player downloads now. */
  downloading?: string;
}

export type Orientation = "" | "landscape" | "portrait" | "rotate90" | "rotate180" | "rotate270";

export type Storage = "" | "external";

export interface Device {
  id: number;
  node_id: number | null;
  name: string;
  status: "pending" | "active" | "blocked";
  /** How Marquee Player turns the picture. */
  orientation: Orientation;
  /** Where Marquee Player keeps the files. */
  storage: Storage;
  /** Labels on the screen, as on sites. */
  tags?: string[];
  /** The operator keeps this screen on its player version. */
  hold_updates?: boolean;
  pairing_code?: string;
  auth_mode: "link" | "basic";
  auth_user: string;
  has_password: boolean;
  url?: string;
  user_agent: string;
  last_ip: string;
  last_seen_at: string | null;
  created_at: string;
  next_check_at: string | null;
  offline_since: string | null;
  info?: DeviceInfo; // Marquee Player only
  /** The device's number ("PEG-E76ECFFF"), as its settings screen shows it. */
  player?: string;
}

/** What Marquee Player reports about its device; 0 / "" = unknown. */
export interface DeviceInfo {
  /** Empty for clients: they see the device by its number only. */
  manufacturer: string;
  model: string;
  android: string;
  sdk: number;
  app: string;
  screen_w: number;
  screen_h: number;
  density: number;
  video_max_w: number;
  video_max_h: number;
  hevc: boolean;
  free_bytes: number;
  total_bytes: number;
  /** The USB stick or SD card the player may use; absent when it sees none. */
  ext_free_bytes?: number;
  ext_total_bytes?: number;
  /** Where the files are now (Marquee Player 0.17 and later). */
  storage?: "internal" | "external";
  local_ip: string;
  uptime_s: number;
  /** The player is the device owner: it updates itself without asking. */
  owner?: boolean;
  /** May come to the front by itself (boot, screen on, after an update); absent from older players. */
  autostart?: boolean;
  /** May install the updates the hub offers. */
  installs?: boolean;
  tv?: boolean;
}

/** A client's plan: may its own admins add and remove divisions and sites,
 *  and how many sites it may have (0 = no limit). */
export interface Plan {
  self_tree: boolean;
  max_sites: number;
  sites: number;
}

export interface Tree {
  nodes: TreeNode[];
  devices: Device[];
  /** Per client id, for every client in the tree. */
  plans: Record<number, Plan>;
  server_time: string;
  hub_url?: string; // super admin only
  player_app?: string; // Marquee Player version the hub hands out
  hub_version?: string;
}

export interface MediaWarning {
  level: "info" | "warn" | "error";
  code: string;
  message: string;
}

export interface Media {
  id: number;
  node_id: number;
  client_id: number;
  name: string;
  kind: "image" | "video" | "audio";
  sha256: string;
  ext: string;
  size: number;
  width: number;
  height: number;
  duration_ms: number;
  video_codec: string;
  audio_codec: string;
  fps: number;
  bitrate: number;
  status: "processing" | "ready" | "failed";
  error: string;
  has_thumb: boolean;
  created_at: string;
  warnings: MediaWarning[];
  owner_name: string;
  source_id: number | null;
  can_edit: boolean;
  convertible: boolean;
  /** Drawn by the hub from text; can be edited in place. */
  is_board: boolean;
  /** How many campaigns use the file in any version: 0 = it can be deleted. */
  uses: number;
  /** A new version of it may be uploaded in its place. */
  replaceable: boolean;
  /** While a new version is processed: the file it will replace. */
  replaces_name?: string;
  /** While processing: waiting behind other files, being checked or converted. */
  step?: "queued" | "check" | "convert";
  progress?: number;
  /** Its place among the conversions waiting, from 1. */
  position?: number;
  /** Roughly how many seconds until it is done. */
  eta_s?: number;
}

/** A picture the hub draws from text (menu, price list, hours, timetable). */
export interface Board {
  w: number;
  h: number;
  title: string;
  subtitle?: string;
  rows: BoardRow[];
  footer?: string;
  qr?: string;
  /** A date (YYYY-MM-DD); {дни} / {days} in the texts become the days left. */
  count_to?: string;
  /** A Google Sheet or CSV link the rows come from; rows then hold the last rows read. */
  sheet?: string;
  sheet_header?: boolean;
  /** Why the table could not be read last time (the board keeps its last rows). */
  sheet_error?: string;
  /** Makes the board a forecast: the subtitle and the rows are written from it. */
  weather?: BoardWeather;
  weather_error?: string;
  font: TextStyle["font"];
  background: string;
  image_id?: number;
  title_color: string;
  text_color: string;
  value_color: string;
}

export interface BoardWeather {
  place: string;
  lat: number;
  lon: number;
  days: number;
}

export interface Place {
  name: string;
  detail: string;
  lat: number;
  lon: number;
}

export interface BoardRow {
  name: string;
  value?: string;
}

export interface CampaignItem {
  media_id: number;
  duration_s: number;
  every?: number; // >= 2: shown as every Nth item
}

export interface CampaignSpec {
  items: CampaignItem[];
  audio_id?: number;
  fit: "meet" | "fill" | "slice";
  targets: number[];
  /** Single screens the campaign also plays on, besides the targets' screens. */
  devices?: number[];
  /** Labels: every site and screen under the campaign's node with one of them. */
  tags?: string[];
  /** Only the screens of this shape, among all of the above. */
  screens?: "" | "landscape" | "portrait";
  start: string;
  end: string;
  days: number[] | null;
  time_from: string;
  time_to: string;
  /** Further daily windows besides time_from-time_to (breakfast and dinner, say). */
  times?: TimeWindow[];
  priority: number;
  order?: "" | "shuffle";
  /** Own ads only: plays this many times a day within the clients' content. */
  per_day?: number;
  /** Splits the screen: the playlist gets the rest, the zone loops its pictures. */
  zone?: CampaignZone;
  /** The time in a corner, drawn by Marquee Player. */
  clock?: CampaignClock;
}

export interface TimeWindow {
  from: string;
  to: string;
}

export interface CampaignClock {
  corner: "tl" | "tr" | "bl" | "br";
  size: "s" | "m" | "l";
  date: boolean;
}

export interface CampaignZone {
  side: "left" | "right" | "top" | "bottom";
  percent: number; // of the width (left, right) or height (top, bottom)
  fit: "meet" | "fill" | "slice";
  items: { media_id: number; duration_s: number }[];
}

export type CampaignState = "draft" | "pending" | "active" | "scheduled" | "expired" | "stopped";

export interface CampaignVersion {
  id: number;
  number: number;
  status: "pending" | "approved" | "rejected";
  created_at: string;
  review_comment: string;
  spec: CampaignSpec;
  created_by_name: string;
  reviewed_by_name: string;
}

export interface CampaignSummary {
  id: number;
  name: string;
  node_id: number;
  owner_name: string;
  state: CampaignState;
  live: CampaignVersion | null;
  has_pending: boolean;
  draft_dirty: boolean;
  can_edit: boolean;
  can_publish: boolean;
  can_admin: boolean;
  needs_review: boolean;
  updated_at: string;
}

export interface CampaignDetail extends CampaignSummary {
  draft: CampaignSpec;
  versions: CampaignVersion[];
  ready: number;
  devices: number;
  late: number;
  latest_check?: string;
}

export interface PollPolicy {
  mode: "interval" | "times";
  minutes: number;
  times: string[] | null;
  spread_min: number;
}

export interface PollInfo {
  own: PollPolicy | null;
  effective: PollPolicy;
  description: string;
  from_node_id: number;
  from_name: string;
  can_edit: boolean;
}

export interface BackupResult {
  at: string;
  file?: string;
  size?: number;
  media_copied: number;
  error?: string;
}

export type Quality = "high" | "normal" | "small";

/** How an upload is prepared for the players (see media.Prep). */
export interface Prep {
  image_screen: string;
  image_quality: Quality;
  video_auto: "off" | "problems" | "always";
  video_max: number;
  video_quality: Quality;
}

/** The processing choice that applies at a node, and where it comes from. */
export interface NodePrep {
  effective: Prep;
  own: boolean; // set on this node
  from_node_id: number; // 0 = the hub settings
  from_name?: string;
  can_edit: boolean;
}

export interface Brand {
  logo_id?: number;
  colors: string[]; // #rrggbb
  font?: TextStyle["font"];
}

export interface NodeBrand {
  brand: Brand;
  logo: Media | null;
  own: boolean;
  from_node_id: number; // 0 = none set above
  from_name?: string;
  can_edit: boolean;
}

export interface HubSettings extends Prep {
  public_url: string;
  hub_url: string;
  hub_private: boolean;
  detected_urls: string[];
  hub_url_fixed: boolean;
  smtp_host: string;
  smtp_port: number;
  smtp_user: string;
  smtp_pass?: string;
  smtp_from: string;
  alert_emails: string[];
  alert_admins: boolean;
  alert_grace_min: number;
  backup_time: string;
  backup_keep: number;
  backup_dir: string;
  has_password: boolean;
  backup_path: string;
  last_backup: BackupResult;
  backups: { name: string; size: number; at: string }[];
  default_poll: PollPolicy;
  default_poll_text: string;
  default_poll_own: boolean;
}

export interface BillingRow {
  client_id: number;
  name: string;
  device_days: number;
  devices: number;
  active_end: number;
}

export interface Approval {
  campaign_id: number;
  campaign_name: string;
  node_id: number;
  owner_name: string;
  version_id: number;
  number: number;
  created_by_name: string;
  created_at: string;
}

export interface UploadResult {
  name: string;
  media?: Media;
  error?: string;
}

/** What an upload rejects with when the user cancels it. */
export class Canceled extends Error {}

/** Aborts xhr when signal fires, rejecting with Canceled. */
function cancelOn(xhr: XMLHttpRequest, signal: AbortSignal | undefined, reject: (e: Error) => void) {
  if (!signal) return;
  if (signal.aborted) {
    reject(new Canceled());
    return;
  }
  signal.addEventListener("abort", () => xhr.abort(), { once: true });
  xhr.onabort = () => reject(new Canceled());
}

/** Uploads one file with progress; XHR because fetch has no upload progress. */
export function uploadFile(nodeId: number, file: File, onProgress: (fraction: number) => void, prep?: Prep, signal?: AbortSignal, replaces?: number): Promise<UploadResult> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    cancelOn(xhr, signal, reject);
    if (signal?.aborted) return;
    xhr.open("POST", `/api/media?node_id=${nodeId}` + (replaces ? `&replaces=${replaces}` : ""));
    xhr.setRequestHeader("X-Marquee", "1");
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    xhr.onload = () => {
      if (xhr.status !== 200) {
        let msg = xhr.statusText;
        try {
          msg = JSON.parse(xhr.responseText).error ?? msg;
        } catch {
          /* not JSON */
        }
        reject(new ApiError(xhr.status, msg));
        return;
      }
      // A ZIP answers once per file in it: the first failure, if any, stands for all.
      const results = JSON.parse(xhr.responseText) as UploadResult[];
      resolve(results.find((r) => r.error) ?? results[0] ?? { name: file.name, error: "empty response" });
    };
    xhr.onerror = () => reject(new ApiError(0, "Връзката прекъсна"));
    const fd = new FormData();
    if (prep) fd.append("prep", JSON.stringify(prep)); // must come before the file
    fd.append("file", file, file.name);
    xhr.send(fd);
  });
}

/** Creates a draft campaign in nodeId from a file made by "Изтегли кампанията". */
export function importCampaign(nodeId: number, file: File, onProgress: (fraction: number) => void, signal?: AbortSignal): Promise<{ id: number }> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    cancelOn(xhr, signal, reject);
    if (signal?.aborted) return;
    xhr.open("POST", `/api/campaigns/import?node_id=${nodeId}`);
    xhr.setRequestHeader("X-Marquee", "1");
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    xhr.onload = () => {
      if (xhr.status !== 201) {
        let msg = xhr.statusText;
        try {
          msg = JSON.parse(xhr.responseText).error ?? msg;
        } catch {
          /* not JSON */
        }
        reject(new ApiError(xhr.status, msg));
        return;
      }
      resolve(JSON.parse(xhr.responseText));
    };
    xhr.onerror = () => reject(new ApiError(0, "Връзката прекъсна"));
    const fd = new FormData();
    fd.append("file", file, file.name);
    xhr.send(fd);
  });
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: { "Content-Type": "application/json", "X-Marquee": "1" },
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
  });
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

// Server messages are English; show the common ones in Bulgarian, or in
// nicer English through t() (see i18n/en/shell.ts).
const messages: Record<string, string> = {
  "wrong e-mail or password": "Грешен имейл или парола",
  "too many failed attempts, try again later": "Твърде много грешни опити. Опитайте след 15 минути.",
  forbidden: "Нямате права за това действие",
  "already exists": "Вече съществува",
  "not empty: remove children, devices, campaigns and files first":
    "Не е празно: първо премахнете подзвената, устройствата, кампаниите и файловете в него",
  "password must be at least 10 characters": "Паролата трябва да е поне 10 символа",
  "no pending device with this code": "Няма чакащо устройство с този код",
  "still processing, try again in a minute": "Файлът още се обработва. Опитайте пак след минута.",
  "too many wrong codes, try again later": "Твърде много грешни кодове. Опитайте след 15 минути.",
  "devices can only be placed on a site": "Устройство се добавя само към обект",
  "the device is not on a site": "Устройството не е на обект",
  "unsupported file type": "Неподдържан тип файл",
  "file too large": "Файлът е твърде голям",
  "not a valid ZIP archive": "Повреден ZIP архив",
  "the ZIP archive has no pictures, videos or sound": "В ZIP архива няма снимки, видео или аудио",
  "the ZIP archive has too many files": "ZIP архивът има твърде много файлове (най-много 200)",
  "ffmpeg is not available on the server": "На сървъра няма ffmpeg",
  "used in a campaign": "Файлът се използва в кампания",
  "the playlist is empty": "Плейлистът е празен",
  "last super admin": "Това е последният активен Супер Админ: първо направете друг човек Супер Админ",
  "kind must be super or manager": "Изберете роля",
  "too many frequent items": "Твърде много елементи са с „по-често“: не остава място за останалите",
  "choose where the campaign plays": "Изберете къде да се излъчва кампанията",
  "end must be after start": "Краят трябва да е след началото",
  "the client's units and sites are set up by the hub operator": "Направленията и обектите ги добавя операторът на системата",
  "a plan is set on a client": "Пакетът се задава на клиент",
  "an emergency message runs for up to a week": "Спешното съобщение може да върви най-много седмица",
  "this file cannot be replaced": "Този файл не може да се замени",
  "a new version is one file of the same kind: a video for a video, a picture for a picture": "Новата версия е един файл от същия вид: видео за видео, снимка за снимка",
  "no such file here": "Файлът не е в това звено",
  "only a division or a site moves": "Мести се само направление или обект",
  "a node moves under the client or a division of the same client, not under itself": "Звеното се мести под клиента или под направление на същия клиент, не под себе си",
  "a division with units cannot become a site": "Направление със звена под себе си не може да стане обект",
  "a site with screens cannot become a division": "Обект със свързани екрани не може да стане направление",
  "bad number of sites": "Невалиден брой обекти",
  "a file moves up to a node above it": "Файл се мести само към звено над него",
  "targets must be within the campaign's node": "Може да се излъчва само в звеното на кампанията и под него",
  "labels go on sites": "Етикети се слагат само на обекти",
  "labels are for a client's own campaigns": "Етикетите са за кампаниите на клиентите",
  "a label is empty": "Има празен етикет",
  "stop the campaign before deleting it": "Първо спрете кампанията",
  "a campaign moves up to a node above it": "Кампанията може да се премести само в звено над нея",
  "version is not waiting for approval": "Тази версия вече е прегледана",
  "set both time_from and time_to, or neither": "Задайте и двата часа или нито един",
  "time_from and time_to must differ": "Часовете от и до трябва да са различни",
  "add at least one image": "Добавете поне една снимка",
  "every image must last longer than the transition": "Всяка снимка трябва да стои по-дълго от прехода",
  "image duration must be 1..120 s": "Снимка стои от 1 до 120 секунди",
  "the video may be at most 30 minutes": "Видеото може да е най-много 30 минути",
  "media not ready": "Файл още се обработва",
  "media from another branch": "Файл от друго звено не може да се ползва тук",
  "unknown media": "Файлът не е намерен",
  "text may be at most 300 characters": "Текстът може да е най-много 300 знака",
  "font not available on the server": "Шрифтът липсва на сървъра",
  "invalid font": "Този шрифт не е достъпен тук",
  "a TTF or OTF file of up to 15 MB": "Изберете TTF или OTF файл до 15 MB",
  "not a font file": "Файлът не е шрифт",
  "the font has no Cyrillic letters": "Шрифтът няма кирилица: българският текст би излязъл с квадратчета",
  "write a title or at least one row": "Напишете заглавие или поне един ред",
  "the board is still being drawn": "Таблото още се рисува",
  "invalid table link": "Невалиден линк към таблица",
  "the table is not CSV": "Линкът не води до таблица",
  "the table link points to a local address": "Линкът сочи към локален адрес — хъбът чете само таблици от интернет",
  "the table could not be opened": "Таблицата не може да се отвори",
  "the table is not shared": "Таблицата не е споделена — в Google Sheets: Споделяне → „Всеки с линка“ → Читател",
  "the table is too big": "Таблицата е твърде голяма",
  "the table has no rows": "Таблицата няма редове",
  "the forecast could not be read": "Прогнозата не може да се прочете",
  "the forecast is empty": "Прогнозата е празна",
  "the place search is not available": "Търсенето на места не е достъпно",
  "write a place to search for": "Напишете място за търсене",
  "choose a place for the forecast": "Изберете място за прогнозата",
  "a board takes its rows from a table or from the weather, not both": "Таблото взима редовете от таблица или от прогнозата, не от двете",
  "interval must be 1..1440 minutes": "Интервалът е от 1 до 1440 минути",
  "give 1..48 check times": "Въведете от 1 до 48 часа за проверка",
  "spread must be 0..120 minutes": "Разпределението е от 0 до 120 минути",
  "invalid SMTP port": "Невалиден SMTP порт",
  "invalid sender address": "Невалиден адрес на подателя",
  "grace must be 1..1440 minutes": "Толерансът е от 1 до 1440 минути",
  "invalid backup time": "Невалиден час за резервно копие",
  "keep 1..365 backups": "Пазят се от 1 до 365 копия",
  "e-mail is not configured": "Имейлът не е настроен",
  "month must be YYYY-MM": "Невалиден месец",
  "invalid hub address": "Невалиден адрес: въведете IP (напр. 85.10.20.30) или http://IP:порт",
  "set how many times a day the ad plays": "Задайте колко пъти на ден да се излъчва рекламата",
  "times per day are only for your own ads": "„Пъти на ден“ е само за собствената реклама",
  "times per day must be between 1 and 200": "Пъти на ден: от 1 до 200",
  "not a campaign file": "Това не е файл с кампания",
  "damaged campaign file": "Файлът с кампанията е повреден",
  "no file": "Изберете файл",
};

export interface Slideshow {
  items: Slide[];
  audio_id?: number;
  transition: string;
  transition_s: number;
  motion: boolean;
  background: "blur" | "black" | "crop";
  portrait: boolean;
  text_style: TextStyle;
  repeat_to_s?: number;
  logo?: SlideshowLogo;
  qr?: SlideshowQR;
}

export interface SlideshowQR {
  text: string;
  corner: "tl" | "tr" | "bl" | "br";
  size: "s" | "m" | "l";
}

/** The look of a slideshow without its pictures. */
export interface SlideshowStyle {
  transition: string;
  transition_s: number;
  motion: boolean;
  background: Slideshow["background"];
  portrait: boolean;
  text_style: TextStyle;
  repeat_to_s?: number;
  logo_corner?: SlideshowLogo["corner"];
  logo_size?: SlideshowLogo["size"];
}

export interface SavedStyle {
  id: number;
  node_id: number;
  name: string;
  style: SlideshowStyle;
  owner_name: string;
  can_delete: boolean;
}

export interface SlideshowLogo {
  media_id: number;
  corner: "tl" | "tr" | "bl" | "br";
  size: "s" | "m" | "l";
}

export interface Slide {
  media_id: number;
  duration_s: number;
  text?: string;
  text_pos?: "top" | "center" | "bottom";
}

export interface TextStyle {
  /** A built-in font ("arial") or one the client uploaded ("f:12"). */
  font: string;
  size: "s" | "m" | "l" | "xl";
  color: string;
  box: "none" | "dark" | "light";
  /** How the caption comes in; none when missing. */
  anim?: "fade" | "rise" | "slide";
}

/** A message the hub answered with, in the user's language. */
export function serverText(msg: string): string {
  if (messages[msg]) return t(messages[msg]);
  const n = /^the table answered (\d+)$/.exec(msg);
  if (n) return t("Таблицата отговори с грешка {code}", { code: n[1] });
  if (msg.startsWith("campaigns from above") || msg.startsWith("files from above")) {
    // "campaigns from above play here: "A", "B"; files from above are used here: "X""
    return msg.split("; ").map((part) => {
      const names = part.slice(part.indexOf(": ") + 2).replace(/"/g, "");
      return part.startsWith("campaigns")
        ? t("Кампании на звената, които напуска, вървят на неговите екрани: {names}. Махнете го от тях или ги преместете по-нагоре.", { names })
        : t("Кампаниите му ползват файлове от звената, които напуска: {names}. Преместете файловете по-нагоре от „Медия“.", { names });
    }).join(" ");
  }
  const sites = /^the plan allows up to (\d+) sites$/.exec(msg);
  if (sites) return t("Пакетът ви е до {n} обекта. За още се обърнете към оператора на системата.", { n: sites[1] });
  return t(msg);
}

export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    if (messages[e.message] || e.message.startsWith("the table answered") || e.message.startsWith("the plan allows") ||
      e.message.startsWith("campaigns from above") || e.message.startsWith("files from above")) return serverText(e.message);
    const m = /^media "(.+)" is not (ready yet|available here)$/.exec(e.message);
    if (m) return m[2] === "ready yet" ? t("„{name}“ още се обработва", { name: m[1] }) : t("„{name}“ не е достъпен за това звено", { name: m[1] });
    return t(e.message);
  }
  return String(e);
}
