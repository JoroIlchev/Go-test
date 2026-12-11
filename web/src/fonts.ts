import { useEffect, useState } from "react";
import { api } from "./api";

/** A font to pick: its key on the hub, its name and the CSS family that
 *  previews it in the browser. */
export type FontChoice = [string, string, string];

// The built-in fonts, which every hub has.
export const FONTS: FontChoice[] = [
  ["arial", "Arial", "Arial, sans-serif"],
  ["segoe", "Segoe UI", "'Segoe UI', sans-serif"],
  ["impact", "Impact (реклами)", "Impact, sans-serif"],
  ["verdana", "Verdana", "Verdana, sans-serif"],
  ["georgia", "Georgia", "Georgia, serif"],
  ["comic", "Comic Sans", "'Comic Sans MS', cursive"],
];

interface ClientFont {
  key: string;
  id: number;
  name: string;
}

const loaded = new Set<number>();

/** Makes an uploaded font usable in the previews, once per page. */
function loadFace(id: number) {
  if (loaded.has(id)) return;
  loaded.add(id);
  try {
    new FontFace(`mq-font-${id}`, `url(/api/fonts/${id}/file)`).load().then((f) => document.fonts.add(f)).catch(() => {});
  } catch {
    /* an old browser: the preview falls back to a built-in font */
  }
}

/** The fonts a node may draw with: its client's own first, then the
 *  built-in ones. reload() picks up one just uploaded. */
export function useFonts(nodeId: number | null): { fonts: FontChoice[]; reload: () => void } {
  const [own, setOwn] = useState<ClientFont[]>([]);
  const [tick, setTick] = useState(0);
  useEffect(() => {
    if (nodeId === null) return;
    let live = true;
    api<ClientFont[]>("GET", `/api/nodes/${nodeId}/fonts`)
      .then((list) => { if (live) { list.forEach((f) => loadFace(f.id)); setOwn(list); } })
      .catch(() => {});
    return () => { live = false; };
  }, [nodeId, tick]);
  const fonts: FontChoice[] = [...own.map((f): FontChoice => [f.key, f.name, `'mq-font-${f.id}', sans-serif`]), ...FONTS];
  return { fonts, reload: () => setTick((n) => n + 1) };
}

/** The CSS family of a font key, for a preview. */
export function familyOf(fonts: FontChoice[], key: string | undefined): string {
  return fonts.find((f) => f[0] === key)?.[2] ?? "sans-serif";
}
