// Taking a page's thumbnail (internal/server/thumbnails.go): the viewer of
// an owner or editor asks the page's SDK, once the page has loaded, to draw
// itself, and uploads the picture as the thumbnail of the version shown.
// The SDK declines once someone has used the page; older versions, served
// with an older SDK, never answer.

import snapshotLib from "modern-screenshot?url";
import { api } from "./api";

/** Where pages import the drawer from: Specola's own origin. */
const LIB = new URL(snapshotLib, location.origin).href;

// Safari draws SVG foreignObject unreliably: no thumbnails taken there.
export const canCapture = () => !/^((?!chrome|android|crios|fxios).)*safari/i.test(navigator.userAgent);

let seq = 0;

/** Asks the page in frame for its picture; null if it doesn't give one. */
export function requestSnapshot(frame: HTMLIFrameElement, timeoutMs = 20_000): Promise<Blob | null> {
  const id = `snap-${++seq}`;
  return new Promise((resolve) => {
    const done = (b: Blob | null) => {
      clearTimeout(timer);
      removeEventListener("message", onMessage);
      resolve(b);
    };
    const onMessage = (e: MessageEvent) => {
      if (e.source !== frame.contentWindow || e.data?.specola !== "snapshot" || e.data.id !== id) return;
      done(e.data.ok && e.data.blob instanceof Blob ? e.data.blob : null);
    };
    const timer = setTimeout(() => done(null), timeoutMs);
    addEventListener("message", onMessage);
    frame.contentWindow?.postMessage({ specola: "snapshot", id, lib: LIB, width: 1280 }, "*");
  });
}

/** Takes and stores the thumbnail of version of page id; its hash, or null. */
export async function captureThumbnail(frame: HTMLIFrameElement, id: string, version: number): Promise<string | null> {
  if (!canCapture()) return null;
  const blob = await requestSnapshot(frame);
  if (!blob || blob.size < 100) return null;
  try {
    return (await api.setThumbnail(id, version, blob)).thumb;
  } catch (e) {
    console.warn("thumbnail:", e);
    return null;
  }
}
