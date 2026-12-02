// The app's routes are paths (/page/{id}, /folder/{id}, /settings, ...): the server
// and the service worker answer every one of them with the shell. Links to
// them are plain <a href="/...">, followed here without reloading.

import { flushSync } from "svelte";

/** The current location; seq moves on every navigation, even to the same path. */
export const nav = $state({ path: location.pathname, seq: 0 });

// A change of place cross-fades (View Transitions), where the browser can
// and the reader hasn't asked for less motion.
function update() {
  const apply = () => {
    nav.path = location.pathname;
    nav.seq++;
  };
  const doc = document as Document & { startViewTransition?: (cb: () => void) => unknown };
  if (doc.startViewTransition && location.pathname !== nav.path && !matchMedia("(prefers-reduced-motion: reduce)").matches)
    doc.startViewTransition(() => flushSync(apply));
  else apply();
}

export function navigate(href: string, opts: { replace?: boolean; state?: unknown } = {}) {
  const state = opts.state ?? null;
  if (opts.replace) history.replaceState(state, "", href);
  else history.pushState(state, "", href);
  update();
}

// Paths the server answers itself (internal/server): a link there leaves the
// app. The app's own routes must stay clear of them.
const SERVER_PATHS =
  /^\/(api|app|app-icons|locales|view|s|b|p|t|tools|auth|mcp|upload|internal|healthz|public-sw\.js|\.well-known)(\/|$)/;

addEventListener("popstate", update);

document.addEventListener("click", (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = (e.target as Element | null)?.closest?.("a");
  if (!a || !a.href || (a.target && a.target !== "_self") || a.hasAttribute("download")) return;
  const u = new URL(a.href);
  if (u.origin !== location.origin || SERVER_PATHS.test(u.pathname)) return;
  e.preventDefault();
  const href = u.pathname + u.search + u.hash;
  // The same place again: not a new history entry, and what it keeps stays.
  if (href === location.pathname + location.search + location.hash) navigate(href, { replace: true, state: history.state });
  else navigate(href);
});
