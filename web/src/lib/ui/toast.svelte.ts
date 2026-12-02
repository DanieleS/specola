// Short messages at the bottom of the screen: what just happened, and Undo
// for what can be taken back. They replace the browser's alert() and
// confirm(): an action happens at once and can be undone for a few seconds.

import type { IconName } from "./Icon.svelte";

export type Toast = {
  id: number;
  text: string;
  icon?: IconName;
  tone?: "ok" | "bad";
  undo?: () => void | Promise<void>;
  leaving?: boolean;
};

export const toasts = $state<Toast[]>([]);
let next = 1;

export function toast(text: string, opts: { icon?: IconName; tone?: "ok" | "bad"; undo?: Toast["undo"]; ms?: number } = {}) {
  const t: Toast = { id: next++, text, icon: opts.icon, tone: opts.tone, undo: opts.undo };
  toasts.push(t);
  // Never more than three at once: the oldest goes.
  while (toasts.length > 3) toasts.shift();
  setTimeout(() => dismiss(t.id), opts.ms ?? (opts.undo ? 6000 : opts.tone === "bad" ? 5000 : 2400));
  return t.id;
}

export function dismiss(id: number) {
  const t = toasts.find((x) => x.id === id);
  if (!t || t.leaving) return;
  t.leaving = true;
  setTimeout(() => {
    const i = toasts.findIndex((x) => x.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, 220);
}

/** An error as a toast: the message the server gave, or what failed. */
export function toastError(e: unknown) {
  toast(e instanceof Error ? e.message : String(e), { tone: "bad", icon: "alert" });
}
