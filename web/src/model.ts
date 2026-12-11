import type { Device, Kind, Plan, Role, TreeNode, User } from "./api";
import { t } from "./i18n";

// Getters: the label follows the current language.
export const kindLabel: Record<Kind, string> = {
  get client() { return t("Клиент"); },
  get group() { return t("Направление"); },
  get site() { return t("Обект"); },
};

export class TreeIndex {
  byId = new Map<number, TreeNode>();
  children = new Map<number | null, TreeNode[]>();
  devicesBySite = new Map<number, Device[]>();

  constructor(public nodes: TreeNode[], public devices: Device[], public plans: Record<number, Plan> = {}) {
    for (const n of nodes) this.byId.set(n.id, n);
    for (const n of nodes) {
      // A node whose parent is not visible to this user is shown as a root.
      const key = n.parent_id !== null && this.byId.has(n.parent_id) ? n.parent_id : null;
      if (!this.children.has(key)) this.children.set(key, []);
      this.children.get(key)!.push(n);
    }
    for (const d of devices) {
      if (d.node_id === null) continue;
      if (!this.devicesBySite.has(d.node_id)) this.devicesBySite.set(d.node_id, []);
      this.devicesBySite.get(d.node_id)!.push(d);
    }
  }

  /** Ancestors from the top visible node down to n itself. */
  chain(n: TreeNode): TreeNode[] {
    const out: TreeNode[] = [];
    for (let cur: TreeNode | undefined = n; cur; cur = cur.parent_id ? this.byId.get(cur.parent_id) : undefined) {
      out.unshift(cur);
    }
    return out;
  }

  label(n: TreeNode): string {
    return this.chain(n).map((x) => x.name).join(" › ");
  }

  sites(): TreeNode[] {
    return this.nodes.filter((n) => n.kind === "site").sort((a, b) => this.label(a).localeCompare(this.label(b)));
  }

  /** The plan of n's client; open (no limits) when unknown. */
  plan(n: TreeNode): Plan {
    return this.plans[n.client_id] ?? { self_tree: true, max_sites: 0, sites: 0 };
  }

  /** The sites in n's whole subtree, n itself included. */
  sitesUnder(n: TreeNode): TreeNode[] {
    const out = n.kind === "site" ? [n] : [];
    for (const c of this.children.get(n.id) ?? []) out.push(...this.sitesUnder(c));
    return out;
  }

  /** Devices in n's whole subtree. */
  devicesUnder(n: TreeNode): Device[] {
    const out: Device[] = [...(this.devicesBySite.get(n.id) ?? [])];
    for (const c of this.children.get(n.id) ?? []) out.push(...this.devicesUnder(c));
    return out;
  }
}

export type Perm = "view" | "create" | "edit" | "publish" | "admin";

/** Super admins and managers: the hub operator's people. */
export const isStaff = (u: User) => u.is_super || u.is_manager;

/** Mirrors auth.ManagesClient: full rights on the whole client. */
export const managesClient = (u: User, clientId: number) =>
  u.is_super || (u.is_manager && (u.all_clients || u.clients.includes(clientId)));

/** Mirrors auth.Can on the server; the server still enforces it. */
export function can(u: User, n: TreeNode, idx: TreeIndex, p: Perm): boolean {
  if (managesClient(u, n.client_id)) return true;
  if (u.client_id !== n.client_id) return false;
  const ids = new Set(idx.chain(n).map((x) => x.id));
  return u.roles.some((r) => {
    if (!ids.has(r.node_id)) return false;
    if (r.role === "admin") return true;
    return p === "view" || (p === "create" && r.can_create) || (p === "edit" && r.can_edit) || (p === "publish" && r.can_publish);
  });
}

export function isAdminOf(u: User, n: TreeNode, idx: TreeIndex): boolean {
  return can(u, n, idx, "admin");
}

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 ** 2) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 ** 3) return `${(n / 1024 ** 2).toFixed(1)} MB`;
  return `${(n / 1024 ** 3).toFixed(2)} GB`;
}

export function formatDuration(ms: number): string {
  const s = Math.round(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

export function roleSummary(r: Role): string {
  if (r.role === "admin") return t("Админ");
  const perms = [r.can_create && t("създава"), r.can_edit && t("редактира"), r.can_publish && t("публикува")].filter(Boolean);
  const what = (perms.join(", ") || t("само преглед")) + (r.needs_approval ? t(", с одобрение") : "");
  return t("Редактор ({perms})", { perms: what });
}

// Players poll at least every few minutes; treat 20 minutes of silence as offline.
const ONLINE_WINDOW_MS = 20 * 60 * 1000;
const LATE_GRACE_MS = 10 * 60 * 1000;

export function deviceState(d: Device, serverTime: string): "online" | "offline" | "pending" | "blocked" | "never" {
  if (d.status === "pending") return "pending";
  if (d.status === "blocked") return "blocked";
  if (!d.last_seen_at) return "never";
  if (d.offline_since) return "offline";
  // The device was told when to come back; a little late is still fine.
  if (d.next_check_at) return Date.parse(serverTime) < Date.parse(d.next_check_at) + LATE_GRACE_MS ? "online" : "offline";
  return Date.parse(serverTime) - Date.parse(d.last_seen_at) < ONLINE_WINDOW_MS ? "online" : "offline";
}

export function ago(iso: string | null, serverTime: string): string {
  if (!iso) return t("никога");
  const s = Math.max(0, Math.round((Date.parse(serverTime) - Date.parse(iso)) / 1000));
  if (s < 60) return t("току-що");
  if (s < 3600) return t("преди {n} мин", { n: Math.round(s / 60) });
  if (s < 86400) return t("преди {n} ч", { n: Math.round(s / 3600) });
  const n = Math.round(s / 86400);
  return n === 1 ? t("преди 1 ден") : t("преди {n} дни", { n });
}
