import { useCallback, useEffect, useMemo, useState } from "react";
import { Logo } from "./Logo";
import { LangSwitch } from "./LangSwitch";
import { setLang, t, useLang } from "./i18n";
import { api, ApiError, type Approval, type Device, type Tree, type User } from "./api";
import { CampaignEditor } from "./CampaignEditor";
import { ApprovalsPanel } from "./ApprovalsPanel";
import { isStaff, TreeIndex } from "./model";
import { TeamPanel } from "./TeamPanel";
import { Login } from "./Login";
import { Sidebar } from "./Sidebar";
import { NodePanel } from "./NodePanel";
import { DevicePanel } from "./DevicePanel";
import { PendingPanel } from "./PendingPanel";
import { ScreensPanel } from "./ScreensPanel";
import { DashboardPanel } from "./DashboardPanel";
import { NewClientPanel } from "./NewClientPanel";
import { SettingsPanel } from "./SettingsPanel";
import { BillingPanel } from "./BillingPanel";
import { LogsPanel } from "./LogsPanel";
import { TrustedPanel } from "./TrustedPanel";

export type Selection =
  | { type: "node"; id: number }
  | { type: "device"; id: number }
  | { type: "campaign"; id: number }
  | { type: "pending" }
  | { type: "screens" }
  | { type: "dashboard" }
  | { type: "approvals" }
  | { type: "new-client" }
  | { type: "settings" }
  | { type: "billing" }
  | { type: "logs" }
  | { type: "team" }
  | { type: "trusted" }
  | null;

const withId = ["node", "device", "campaign"];
const plain = ["dashboard", "pending", "screens", "approvals", "new-client", "settings", "billing", "logs", "team", "trusted"];

/** The page's address for a selection ("#/device/12"), so the browser's Back
 *  and Forward move within the admin and a reload stays where it was. */
function toHash(s: Selection): string {
  if (!s) return "";
  return "#/" + s.type + ("id" in s ? "/" + s.id : "");
}

function fromHash(hash: string): Selection {
  const [type, id] = hash.replace(/^#\/?/, "").split("/");
  if (withId.includes(type) && /^\d+$/.test(id ?? "")) return { type, id: Number(id) } as Selection;
  if (plain.includes(type)) return { type } as Selection;
  return null;
}

export function App() {
  const [me, setMe] = useState<User | null | undefined>(undefined);
  useLang(); // the whole admin re-renders in the new language

  useEffect(() => {
    api<User>("GET", "/api/me")
      .then(setMe)
      .catch(() => setMe(null));
  }, []);
  // The language saved with the user wins over this browser's.
  useEffect(() => {
    if (me?.lang) setLang(me.lang);
  }, [me?.lang]);

  // Stable, or the shell's reload, which depends on it, would run over and over.
  const logout = useCallback(() => setMe(null), []);

  if (me === undefined) return null;
  if (me === null) return <Login onLogin={setMe} />;
  return <Shell me={me} onMe={setMe} onLogout={logout} />;
}

function Shell({ me, onMe, onLogout }: { me: User; onMe: (u: User) => void; onLogout: () => void }) {
  const [tree, setTree] = useState<Tree | null>(null);
  const [pending, setPending] = useState<Device[]>([]);
  const [approvals, setApprovals] = useState<Approval[]>([]);
  const [sel, setSelection] = useState<Selection>(() => fromHash(location.hash));
  // On a phone the tree is a drawer: open until something is picked.
  const [menu, setMenu] = useState(() => fromHash(location.hash) === null);
  const setSel = useCallback((s: Selection) => {
    setSelection(s);
    setMenu(false);
    // Every page opened is a step of the browser's history.
    const h = toHash(s);
    if (h !== location.hash) history.pushState(null, "", h || location.pathname + location.search);
  }, []);
  useEffect(() => {
    const back = () => {
      const s = fromHash(location.hash);
      setSelection(s);
      setMenu(s === null);
    };
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, []);

  const staff = isStaff(me);
  const reload = useCallback(async () => {
    try {
      // Rights change under us: a new client of a manager, the team page.
      onMe(await api<User>("GET", "/api/me"));
      setTree(await api<Tree>("GET", "/api/tree"));
      setApprovals(await api<Approval[]>("GET", "/api/approvals"));
      if (staff) setPending(await api<Device[]>("GET", "/api/devices/pending"));
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onLogout();
    }
  }, [staff, onMe, onLogout]);

  useEffect(() => {
    reload();
    // Keep "last seen" and the pending list fresh while the page is open.
    const t = setInterval(reload, 30_000);
    return () => clearInterval(t);
  }, [reload]);

  const idx = useMemo(() => (tree ? new TreeIndex(tree.nodes, tree.devices, tree.plans) : null), [tree]);

  // The operator's own ads live in a node made on first use.
  async function openHouse() {
    const h = await api<{ id: number }>("POST", "/api/house");
    await reload();
    setSel({ type: "node", id: h.id });
  }

  async function logout() {
    await api("POST", "/api/logout").catch(() => {});
    onLogout();
  }

  let main = (
    <div className="empty">
      {t("Изберете звено от дървото вляво.")}
      <p className="phone-only"><button className="primary" onClick={() => setMenu(true)}>{t("Отвори менюто")}</button></p>
    </div>
  );
  if (sel?.type === "trusted") {
    main = <TrustedPanel />;
  } else if (idx && tree && (sel === null || sel.type === "dashboard")) {
    // The start page: what needs someone, across everything the user sees.
    main = <DashboardPanel idx={idx} serverTime={tree.server_time} playerApp={tree.player_app} onSelect={setSel} />;
  } else if (idx && tree && sel) {
    if (sel.type === "node" && idx.byId.has(sel.id)) {
      main = <NodePanel key={sel.id} me={me} idx={idx} node={idx.byId.get(sel.id)!} serverTime={tree.server_time}
        onChange={reload} onSelect={setSel} />;
    } else if (sel.type === "device") {
      const d = tree.devices.find((x) => x.id === sel.id);
      if (d) main = <DevicePanel key={d.id} me={me} idx={idx} device={d} serverTime={tree.server_time} playerApp={tree.player_app} onChange={reload} onSelect={setSel} />;
    } else if (sel.type === "campaign") {
      main = <CampaignEditor key={sel.id} me={me} idx={idx} id={sel.id} onSelect={(s) => { setSel(s); reload(); }} />;
    } else if (sel.type === "approvals") {
      main = <ApprovalsPanel approvals={approvals} onSelect={setSel} />;
    } else if (sel.type === "pending" && staff) {
      main = <PendingPanel idx={idx} pending={pending} hubUrl={tree.hub_url} serverTime={tree.server_time} onChange={reload} onSelect={setSel} />;
    } else if (sel.type === "screens" && staff) {
      main = <ScreensPanel idx={idx} serverTime={tree.server_time} onSelect={setSel} />;
    } else if (sel.type === "new-client" && staff) {
      main = <NewClientPanel onChange={reload} onSelect={setSel} />;
    } else if (sel.type === "settings" && me.is_super) {
      main = <SettingsPanel />;
    } else if (sel.type === "billing" && (me.is_super || me.can_billing)) {
      main = <BillingPanel />;
    } else if (sel.type === "logs" && (me.is_super || me.can_logs)) {
      main = <LogsPanel />;
    } else if (sel.type === "team" && me.is_super) {
      main = <TeamPanel me={me} clients={(idx.children.get(null) ?? []).filter((n) => !n.house)} onMeChange={reload} />;
    }
  }

  return (
    <div className={"shell" + (menu ? " menu-open" : "")}>
      <header className="topbar">
        <button className="ghost icon menu-btn" onClick={() => setMenu(!menu)} aria-label={t("Меню")} aria-expanded={menu}>☰</button>
        <span className="brand"><Logo size={28} /></span>
        <span className="spacer" />
        <span className="who"><span className="who-name">{me.name || me.email}</span>{me.is_super && <span className="badge">{t("Супер Админ")}</span>}{me.is_manager && <span className="badge">{t("Мениджър")}</span>}</span>
        <LangSwitch save />
        <button className="ghost" onClick={logout}>{t("Изход")}</button>
      </header>
      <div className="menu-back" onClick={() => setMenu(false)} />
      <aside className="sidebar">
        {idx && <Sidebar me={me} idx={idx} pendingCount={pending.length} approvalCount={approvals.length} sel={sel} onSelect={setSel}
          serverTime={tree!.server_time} onHouse={openHouse} />}
        <div className="side-foot">
          <button className={"nav-item" + (sel?.type === "trusted" ? " active" : "")} onClick={() => setSel({ type: "trusted" })}>
            {t("Устройства за вход")}
          </button>
          {tree?.hub_version && <div className="hub-version">{t("Хъб")} v{tree.hub_version}</div>}
        </div>
      </aside>
      <main className="main">{main}</main>
    </div>
  );
}
