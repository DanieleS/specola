// Errors in words, in the app's language. Apart from api.ts, which stays free
// of the UI (e2e/sdk-bridge.mjs bundles pagedata.ts, and through it api.ts,
// on its own).

import { HttpError, Unauthorized, UploadError } from "./api";
import { t, type MessageKey } from "./i18n.svelte";

// What the backend data routes' codes mean to the person who clicked
// (docs/page-backends.md, "Wire formats for data"). The others say the
// server's own message.
const backendCodes: Record<string, MessageKey> = {
  "backend-disabled": "err.backendDisabled",
  "backend-unavailable": "err.backendUnavailable",
  "backend-timeout": "err.backendTimeout",
  "backend-crashed": "err.backendCrashed",
  "too-many-snapshots": "err.tooManySnapshots",
  "snapshot-quota": "err.snapshotQuota",
  "not-manual": "err.notManual",
  "no-data": "err.noData",
  "body-too-large": "err.bodyTooLarge",
};

/** A readable sentence for an error of a backend data call. */
export function backendErrorMessage(e: unknown): string {
  if (e instanceof HttpError) {
    if (e.code === "bad-import") return t("err.badImport", { why: e.detail.trim().replace(/[.]?$/, ".") });
    if (backendCodes[e.code]) return t(backendCodes[e.code]);
    // forbidden says who may ("only the page's owners can …"), and the rest
    // say what is wrong: as a sentence.
    return sentence(e.detail) || t("err.status", { status: e.status });
  }
  if (e instanceof Unauthorized) return t("err.signedOut");
  if (e instanceof UploadError) return e.kind === "cancelled" ? t("err.uploadCancelled") : t("err.uploadFailed");
  return e instanceof Error ? e.message : String(e);
}

const sentence = (s: string) => {
  s = s.trim();
  return s && s[0].toUpperCase() + s.slice(1) + (/[.!?]$/.test(s) ? "" : ".");
};
