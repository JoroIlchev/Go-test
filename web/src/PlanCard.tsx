import { useState } from "react";
import { api, errorText, type Plan, type TreeNode } from "./api";
import { t } from "./i18n";

/** A client's plan, set by the operator's people: may the client's own admins
 *  add and remove divisions and sites, and how many sites it may have. */
export function PlanCard({ node, plan, onChange }: { node: TreeNode; plan: Plan; onChange: () => Promise<void> }) {
  const [editing, setEditing] = useState(false);
  const [selfTree, setSelfTree] = useState(plan.self_tree);
  const [limit, setLimit] = useState(plan.max_sites > 0 ? String(plan.max_sites) : "");
  const [error, setError] = useState("");

  async function save() {
    setError("");
    try {
      await api<Plan>("PUT", `/api/nodes/${node.id}/plan`, { self_tree: selfTree, max_sites: selfTree ? Number(limit) || 0 : 0 });
      await onChange();
      setEditing(false);
    } catch (e) {
      setError(errorText(e));
    }
  }

  function edit() {
    setSelfTree(plan.self_tree);
    setLimit(plan.max_sites > 0 ? String(plan.max_sites) : "");
    setEditing(true);
  }

  const sites = t("{n} обекта", { n: plan.sites });
  return (
    <div className="card">
      <div className="title-row">
        <h3>{t("Пакет")}</h3>
        <span className="spacer" />
        {!editing && <button className="ghost" onClick={edit}>{t("Промени")}</button>}
      </div>
      {!editing && (
        <p>
          {!plan.self_tree
            ? t("Направленията и обектите ги добавяте само вие; админите на клиента не могат.")
            : plan.max_sites > 0
              ? t("Админите на клиента сами добавят направления и обекти, до {max} обекта.", { max: plan.max_sites })
              : t("Админите на клиента сами добавят направления и обекти, без ограничение.")}
          {" "}<span className="muted small">({t("сега")} {sites})</span>
        </p>
      )}
      {editing && (
        <div className="poll-form">
          <label className="radio">
            <input type="radio" checked={!selfTree} onChange={() => setSelfTree(false)} />
            {t("Само ние добавяме направления и обекти")}
          </label>
          <label className="radio">
            <input type="radio" checked={selfTree} onChange={() => setSelfTree(true)} />
            {t("Админите на клиента добавят сами")}
          </label>
          {selfTree && (
            <label className="radio sub">
              {t("Най-много обекта")} <input type="number" min={0} value={limit} className="narrow" placeholder="∞" onChange={(e) => setLimit(e.target.value)} />
              <span className="muted small"> {t("(празно = без ограничение)")}</span>
            </label>
          )}
          <p className="muted small">{t("Устройствата винаги ги добавяте вие. Преименуването остава за админите на клиента.")}</p>
          <div className="inline-form">
            <button className="primary" onClick={save}>{t("Запази")}</button>
            <button className="ghost" onClick={() => setEditing(false)}>{t("Отказ")}</button>
          </div>
        </div>
      )}
      {error && <div className="error">{error}</div>}
    </div>
  );
}
