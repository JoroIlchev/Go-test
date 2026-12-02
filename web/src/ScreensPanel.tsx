import { useState, type ReactNode } from "react";
import type { Device } from "./api";
import { deviceState, type TreeIndex } from "./model";
import { DeviceTable } from "./NodePanel";
import type { Selection } from "./App";
import { t } from "./i18n";

interface Count {
  total: number;
  online: number;
  offline: number;
  never: number;
  blocked: number;
}

function count(devices: Device[], serverTime: string): Count {
  const c: Count = { total: 0, online: 0, offline: 0, never: 0, blocked: 0 };
  for (const d of devices) {
    const st = deviceState(d, serverTime);
    if (st === "pending") continue;
    c.total++;
    c[st]++;
  }
  return c;
}

/** Every paired screen by client: how many there are and which do not
 *  check in, worst first. */
export function ScreensPanel({ idx, serverTime, onSelect }: {
  idx: TreeIndex; serverTime: string; onSelect: (s: Selection) => void;
}) {
  const [open, setOpen] = useState<number | null>(null);
  const clients = (idx.children.get(null) ?? []).filter((n) => !n.house).map((n) => {
    const devices = idx.devicesUnder(n).filter((d) => d.status !== "pending");
    return { node: n, devices, c: count(devices, serverTime) };
  });
  clients.sort((a, b) => b.c.offline - a.c.offline || b.c.never - a.c.never || a.node.name.localeCompare(b.node.name));
  const all = count(clients.flatMap((x) => x.devices), serverTime);

  return (
    <section>
      <h2>{t("Екрани")}</h2>
      <div className="card">
        <p>
          {t("Общо {n} екрана", { n: all.total })}: <span className="dot online" /> {t("{n} онлайн", { n: all.online })}
          {" · "}<span className="dot offline" /> {t("{n} офлайн", { n: all.offline })}
          {all.never > 0 && <>{" · "}<span className="dot" /> {t("{n} не са се свързвали", { n: all.never })}</>}
          {all.blocked > 0 && <>{" · "}<span className="dot blocked" /> {t("{n} блокирани", { n: all.blocked })}</>}
        </p>
        {clients.length === 0 ? <p className="muted">{t("Няма клиенти.")}</p> : (
          <table className="table">
            <thead>
              <tr><th>{t("Клиент")}</th><th>{t("Екрани")}</th><th>{t("Онлайн")}</th><th>{t("Офлайн")}</th><th>{t("Не са се свързвали")}</th></tr>
            </thead>
            <tbody>
              {clients.map(({ node, devices, c }) => {
                const down = devices.filter((d) => deviceState(d, serverTime) !== "online");
                return (
                  <ClientRow key={node.id} name={node.name} c={c} open={open === node.id}
                    onToggle={down.length > 0 ? () => setOpen(open === node.id ? null : node.id) : undefined}
                    onClient={() => onSelect({ type: "node", id: node.id })}>
                    <DeviceTable devices={down} idx={idx} showSite serverTime={serverTime} onSelect={onSelect} />
                  </ClientRow>
                );
              })}
            </tbody>
          </table>
        )}
        <p className="muted small">{t("Екран е офлайн, когато не се е обадил в уговореното време. Щракнете върху реда, за да видите кои са.")}</p>
      </div>
    </section>
  );
}

function ClientRow({ name, c, open, onToggle, onClient, children }: {
  name: string; c: Count; open: boolean; onToggle?: () => void; onClient: () => void; children: ReactNode;
}) {
  return (
    <>
      <tr onClick={onToggle} style={{ cursor: onToggle ? "pointer" : undefined }}>
        <td>
          <span style={{ visibility: onToggle ? "visible" : "hidden" }}>{open ? "▾" : "▸"}</span>{" "}
          <button className="link" onClick={(e) => { e.stopPropagation(); onClient(); }}>{name}</button>
        </td>
        <td>{c.total}</td>
        <td>{c.online}</td>
        <td>{c.offline > 0 ? <span className="tag bad">{c.offline}</span> : 0}</td>
        <td>{c.never > 0 ? <span className="tag warn">{c.never}</span> : 0}</td>
      </tr>
      {open && (
        <tr><td colSpan={5} style={{ paddingLeft: 24 }}>{children}</td></tr>
      )}
    </>
  );
}
