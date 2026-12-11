import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { api, Canceled, errorText, importCampaign, type CampaignState, type CampaignSummary, type TreeNode, type User } from "./api";
import { can, type TreeIndex } from "./model";
import type { Selection } from "./App";
import { t } from "./i18n";

// Bulgarian labels; pass them through t() when shown.
export const stateLabel: Record<CampaignState, string> = {
  draft: "Чернова",
  pending: "Чака одобрение",
  active: "Излъчва се",
  scheduled: "Насрочена",
  expired: "Изтекла",
  stopped: "Спряна",
};

export function StateBadge({ state }: { state: CampaignState }) {
  return <span className={"tag st-" + state}>{t(stateLabel[state])}</span>;
}

export function CampaignList({ me, idx, node, onSelect }: {
  me: User; idx: TreeIndex; node: TreeNode; onSelect: (s: Selection) => void;
}) {
  const [items, setItems] = useState<CampaignSummary[]>([]);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [importing, setImporting] = useState<number | null>(null);
  const cancelImport = useRef<AbortController | null>(null);
  const canCreate = can(me, node, idx, "create");

  async function importFile(file: File) {
    setError("");
    setImporting(0);
    cancelImport.current = new AbortController();
    try {
      const c = await importCampaign(node.id, file, setImporting, cancelImport.current.signal);
      onSelect({ type: "campaign", id: c.id });
    } catch (err) {
      if (!(err instanceof Canceled)) setError(errorText(err));
    } finally {
      cancelImport.current = null;
      setImporting(null);
    }
  }

  const load = useCallback(async () => {
    try {
      setItems(await api<CampaignSummary[]>("GET", `/api/campaigns?node_id=${node.id}`));
    } catch (e) {
      setError(errorText(e));
    }
  }, [node.id]);

  useEffect(() => { load(); }, [load]);

  async function create(e: FormEvent) {
    e.preventDefault();
    try {
      const c = await api<{ id: number }>("POST", "/api/campaigns", { node_id: node.id, name });
      onSelect({ type: "campaign", id: c.id });
    } catch (err) {
      setError(errorText(err));
    }
  }

  return (
    <div className="card">
      {canCreate && (
        <form className="inline-form" onSubmit={create} style={{ marginTop: 0, marginBottom: 12 }}>
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("Име на нова кампания, напр. Черен петък")} required />
          <button className="primary">+ {t("Нова кампания в „{name}“", { name: node.name })}</button>
          <label className="ghost btn-link file-btn" title={t("Кампания, свалена с „Изтегли кампанията“, например от хъба на друг компютър")}>
            {importing === null ? t("Внеси от файл в „{name}“", { name: node.name }) : t("Внасяне… {p}%", { p: Math.round(importing * 100) })}
            <input type="file" accept=".zip" hidden disabled={importing !== null}
              onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ""; if (f) importFile(f); }} />
          </label>
          {importing !== null && <button type="button" className="ghost danger" onClick={() => cancelImport.current?.abort()}>{t("Отказ")}</button>}
        </form>
      )}
      {error && <div className="error">{error}</div>}
      {items.length === 0 ? <p className="muted">{t("Няма кампании.")}</p> : (
        <table className="table">
          <thead><tr><th>{t("Кампания")}</th><th>{t("Състояние")}</th><th>{t("Версия на живо")}</th><th>{t("Ниво")}</th></tr></thead>
          <tbody>
            {items.map((c) => (
              <tr key={c.id}>
                <td><button className="link" onClick={() => onSelect({ type: "campaign", id: c.id })}>{c.name}</button></td>
                <td>
                  <StateBadge state={c.state} />
                  {c.has_pending && c.state !== "pending" && <span className="tag st-pending" style={{ marginLeft: 6 }}>{t("има чакаща версия")}</span>}
                </td>
                <td className="muted">{c.live ? `v${c.live.number}` : "—"}{c.draft_dirty && c.live && ` · ${t("има промени")}`}</td>
                <td className="muted">{c.node_id === node.id ? c.owner_name : <strong>{idx.byId.has(c.node_id) ? idx.label(idx.byId.get(c.node_id)!) : c.owner_name}</strong>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}
