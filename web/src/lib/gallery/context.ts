// What the gallery's tiles and rows share with it, through Svelte context:
// what they do when opened, starred, renamed or dropped on, and what the
// gallery is showing.

import { getContext, setContext } from "svelte";
import type { TreeItem } from "../api";
import type { Tab } from "../gallerynav";

export type GalleryCtx = {
  readonly tab: Tab;
  /** The folder shown, null at a tab's top. */
  readonly parent: string | null;
  /** The item whose name is being changed in place. */
  readonly renaming: string | null;
  /** The folder something is being dragged over. */
  readonly dropOn: string | null;
  /** The item a menu or the peek is for. */
  readonly selected: string | null;
  open(it: TreeItem): void;
  menu(it: TreeItem, anchor: HTMLElement): void;
  peek(it: TreeItem): void;
  star(it: TreeItem): void;
  rename(it: TreeItem, name: string | null): void;
  restore(it: TreeItem): void;
  removeOffline(it: TreeItem): void;
  dragStart(e: DragEvent, it: TreeItem, parent: string | null): void;
  dragOver(e: DragEvent, folder: TreeItem): void;
  dragLeave(folder: TreeItem): void;
  drop(e: DragEvent, folder: TreeItem): void;
};

const KEY = Symbol("gallery");
export const setGallery = (c: GalleryCtx) => setContext(KEY, c);
export const gallery = () => getContext<GalleryCtx>(KEY);
