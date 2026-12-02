// What the gallery, the sidebar, the command palette and the viewer share:
// the layout, a counter that tells them to read the library again after a
// change, and the actions on items that answer at once and can be undone.

import { api, type ItemKind, type TreeItem } from "./api";
import { t } from "./i18n.svelte";
import { toast, toastError } from "./ui/toast.svelte";

export type Layout = "grid" | "list";
const LAYOUT_KEY = "specola:layout";

function savedLayout(): Layout {
  try {
    return localStorage.getItem(LAYOUT_KEY) === "list" ? "list" : "grid";
  } catch {
    return "grid";
  }
}

export const library = $state({
  /** Bumped after anything changes the library: lists read it again. */
  version: 0,
  layout: savedLayout(),
  /** The sidebar is open, as a drawer, on a phone. */
  navOpen: false,
  /** A folder just made, whose name the gallery offers to change at once. */
  renaming: null as string | null,
  /** The command palette is open. */
  palette: false,
  /** The item being dragged, to move it onto a folder. */
  dragging: null as null | { kind: ItemKind; id: string; name: string; parent: string | null },
});

export function changed() {
  library.version++;
}

export function setLayout(l: Layout) {
  library.layout = l;
  try {
    localStorage.setItem(LAYOUT_KEY, l);
  } catch {
    // Not kept.
  }
}

type Starrable = { kind: ItemKind; id: string; name: string; favorite?: boolean };

/** Stars or unstars it at once; puts it back if the server refuses. */
export async function toggleFavorite(it: Starrable) {
  const on = !it.favorite;
  it.favorite = on;
  try {
    await api.setFavorite(it.kind, it.id, on);
    changed();
    toast(on ? t("toast.starred") : t("toast.unstarred"), {
      icon: "star",
      undo: async () => {
        it.favorite = !on;
        await api.setFavorite(it.kind, it.id, !on);
        changed();
      },
    });
  } catch (e) {
    it.favorite = !on;
    toastError(e);
  }
}

/** Archives it, with Undo instead of a confirm() before. */
export async function archiveItem(it: { kind: ItemKind; id: string; name: string }) {
  try {
    await api.archive(it.kind, it.id);
    changed();
    toast(t("toast.archived", { name: it.name }), {
      icon: "archive",
      undo: async () => {
        await api.unarchive(it.kind, it.id);
        changed();
      },
    });
  } catch (e) {
    toastError(e);
  }
}

export async function restoreItem(it: { kind: ItemKind; id: string; name: string }) {
  try {
    await api.unarchive(it.kind, it.id);
    changed();
    toast(t("toast.restored", { name: it.name }), { icon: "restore" });
  } catch (e) {
    toastError(e);
  }
}

/** Moves it into folder dest (null: the user's top level), with Undo. */
export async function moveItem(
  it: { kind: ItemKind; id: string; name: string },
  dest: { id: string | null; name: string },
  from: string | null,
) {
  if (dest.id === from || dest.id === it.id) return;
  try {
    await api.move(it.kind, it.id, dest.id);
    changed();
    toast(t("toast.moved", { name: it.name, folder: dest.name }), {
      icon: "move",
      undo: async () => {
        await api.move(it.kind, it.id, from);
        changed();
      },
    });
  } catch (e) {
    toastError(e);
  }
}

export async function renameItem(it: { kind: ItemKind; id: string; name: string }, name: string) {
  name = name.trim();
  if (!name || name === it.name) return;
  const before = it.name;
  it.name = name;
  try {
    await api.rename(it.kind, it.id, name);
    changed();
  } catch (e) {
    it.name = before;
    toastError(e);
  }
}

export const itemHref = (it: { kind: ItemKind; id: string }) =>
  it.kind === "folder" ? `/folder/${encodeURIComponent(it.id)}` : `/page/${encodeURIComponent(it.id)}`;

export async function copyLink(it: { kind: ItemKind; id: string }) {
  const url = location.origin + itemHref(it);
  try {
    await navigator.clipboard.writeText(url);
    toast(t("toast.linkCopied"), { icon: "link" });
  } catch {
    prompt(t("toast.copyThis"), url);
  }
}

/** Drag data for moving an item onto a folder. */
export const DRAG_TYPE = "application/x-specola-item";

export function startDrag(e: DragEvent, it: TreeItem, parent: string | null) {
  if (!e.dataTransfer) return;
  library.dragging = { kind: it.kind, id: it.id, name: it.name, parent };
  e.dataTransfer.effectAllowed = "move";
  e.dataTransfer.setData(DRAG_TYPE, it.id);
  e.dataTransfer.setData("text/uri-list", location.origin + itemHref(it));
}

export function endDrag() {
  library.dragging = null;
}

/** Whether what is being dragged can go into folder id. */
export const canDropOn = (id: string | null) => !!library.dragging && library.dragging.id !== id && library.dragging.parent !== id;

// Pages opened before, with the version seen then, per browser: a page that
// has a newer version since is marked in the gallery.
const SEEN_KEY = "specola:seen";
const seen: Record<string, number> = (() => {
  try {
    return JSON.parse(localStorage.getItem(SEEN_KEY) ?? "{}") ?? {};
  } catch {
    return {};
  }
})();

export function markSeen(id: string, version: number) {
  if ((seen[id] ?? 0) >= version) return;
  seen[id] = version;
  try {
    // Kept small: the most recent 500.
    const keys = Object.keys(seen);
    for (const k of keys.slice(0, Math.max(0, keys.length - 500))) delete seen[k];
    localStorage.setItem(SEEN_KEY, JSON.stringify(seen));
  } catch {
    // Not kept.
  }
}

/** It was opened before, and has had a new version since. */
export const isNew = (it: { kind: ItemKind; id: string; version?: number }) =>
  it.kind === "page" && !!it.version && seen[it.id] !== undefined && seen[it.id] < it.version;
