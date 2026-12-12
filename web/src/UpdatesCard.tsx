import { useState } from "react";
import { api, errorText, type TreeNode } from "./api";
import { heldBy, type TreeIndex } from "./model";
import { t } from "./i18n";

/** The operator keeps every screen under a node on the Marquee Player version
 *  it has: the hub stops offering its own, so nobody is asked on the screen. */
export function UpdatesCard({ node, idx, onChange }: { node: TreeNode; idx: TreeIndex; onChange: () => Promise<void> }) {
  const [error, setError] = useState("");
  const parent = node.parent_id !== null ? idx.byId.get(node.parent_id) : undefined;
  const above = parent ? heldBy(idx, parent) : undefined;

  async function set(hold: boolean) {
    setError("");
    try {
      await api("PUT", `/api/nodes/${node.id}/updates`, { hold });
      await onChange();
    } catch (e) {
      setError(errorText(e));
    }
  }

  return (
    <div className="card">
      <h3>{t("Обновяване на плейъра")}</h3>
      {above ? (
        <p>{t("Спряно е за целия „{name}“: екраните тук остават на версията си.", { name: above.name })}</p>
      ) : (
        <label className="radio">
          <input type="checkbox" checked={!!node.hold_updates} onChange={(e) => set(e.target.checked)} />
          {t("Спри обновленията на Marquee Player за всички екрани тук")}
        </label>
      )}
      <p className="muted small">{t("Екраните остават на версията, която имат, и не показват съобщение за обновяване; кампаниите и файловете идват както досега. Махнете отметката, когато искате да се обновят.")}</p>
      {error && <div className="error">{error}</div>}
    </div>
  );
}
