import type { Role } from "./api";

// Where the gallery is, in the URL, so that Back goes to the folder you came
// from and a folder can be linked to:
//   /              Home
//   /favorites     (and /shared, /offline, /archived) a tab's top
//   /folder/{id}   a folder
// A folder's URL doesn't say which tab it was reached from: the breadcrumb
// trail that led there is kept in history.state, and worked out from the
// folder itself when the link is opened fresh.

export type Tab = "mine" | "favorites" | "shared" | "offline" | "archived";
export type Crumb = { id: string | null; name: string; role: Role };
export type GalleryLoc = { tab: Tab; stack: Crumb[] };

export const homes: Record<Tab, Crumb> = {
  mine: { id: null, name: "Home", role: "owner" },
  favorites: { id: null, name: "Favorites", role: "viewer" },
  shared: { id: null, name: "Shared with me", role: "viewer" },
  offline: { id: null, name: "Offline", role: "viewer" },
  archived: { id: null, name: "Archived", role: "owner" },
};

export function galleryHref(loc: GalleryLoc): string {
  const here = loc.stack[loc.stack.length - 1];
  if (here.id !== null) return `/folder/${encodeURIComponent(here.id)}`;
  return loc.tab === "mine" ? "/" : `/${loc.tab}`;
}

/** What the URL names: a tab's top, a folder by id, or null if it's elsewhere in the app. */
export function parseGalleryPath(path: string): { tab: Tab } | { folder: string } | null {
  const parts = path.split("/").filter(Boolean);
  if (parts.length === 0) return { tab: "mine" };
  if (parts[0] === "folder") return parts[1] ? { folder: decodeURIComponent(parts[1]) } : null;
  const t = parts[0] as Tab;
  return t in homes && t !== "mine" ? { tab: t } : null;
}

/** The trail kept with this history entry, if it leads to folder. */
export function savedLoc(state: unknown, folder: string): GalleryLoc | null {
  const v = (state as { gallery?: GalleryLoc } | null)?.gallery;
  if (!v || !(v.tab in homes) || !Array.isArray(v.stack) || v.stack.length < 2) return null;
  return v.stack[v.stack.length - 1].id === folder ? v : null;
}

// The last place the gallery showed, per browser tab, so the page viewer's
// back arrow returns to the same folder however the page was reached.
const LAST_KEY = "specola:gallery-href";

export function rememberGallery(href: string) {
  try {
    sessionStorage.setItem(LAST_KEY, href);
  } catch {
    // Not essential.
  }
}

export function lastGalleryHref(): string {
  try {
    const v = sessionStorage.getItem(LAST_KEY);
    return v?.startsWith("/") ? v : "/";
  } catch {
    return "/";
  }
}
