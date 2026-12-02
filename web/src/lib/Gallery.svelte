<script lang="ts">
  // The library: a tab's top (your pages, shared with you, favorites, on
  // this device, archived) or a folder, as a grid of pictures or a list that
  // opens folders in place. Folders come first, then pages; favorites first
  // within each.
  import { untrack } from "svelte";
  import { api, HttpError, type TreeItem } from "./api";
  import ConventionsDialog from "./ConventionsDialog.svelte";
  import { setGallery } from "./gallery/context";
  import ItemRow from "./gallery/ItemRow.svelte";
  import ItemTile from "./gallery/ItemTile.svelte";
  import Peek from "./gallery/Peek.svelte";
  import { galleryHref, homes, parseGalleryPath, rememberGallery, savedLoc, type Crumb, type GalleryLoc, type Tab } from "./gallerynav";
  import { fmtNumber, t } from "./i18n.svelte";
  import {
    archiveItem,
    canDropOn,
    changed,
    copyLink,
    endDrag,
    itemHref,
    library,
    moveItem,
    renameItem,
    restoreItem,
    setLayout,
    startDrag,
    toggleFavorite,
  } from "./library.svelte";
  import MoveDialog from "./MoveDialog.svelte";
  import * as offline from "./offline.svelte";
  import { nav, navigate as go } from "./router.svelte";
  import ShareDialog from "./ShareDialog.svelte";
  import Icon from "./ui/Icon.svelte";
  import Menu, { type MenuItem } from "./ui/Menu.svelte";
  import { toast, toastError } from "./ui/toast.svelte";

  let tab = $state<Tab>("mine");
  let stack = $state<Crumb[]>([homes.mine]);
  // A folder link opened fresh: its trail is being looked up.
  let resolving = $state(false);
  let resolveError = $state("");
  let items = $state<TreeItem[]>([]);
  let loading = $state(true);
  let error = $state("");

  let sharing = $state<{ kind: "folder" | "page"; id: string; name: string; version?: number } | null>(null);
  let moving = $state<TreeItem | null>(null);
  let conventionsFor = $state<{ id: string; name: string } | null>(null);
  let menu = $state<{ it: TreeItem | null; anchor: HTMLElement; items: MenuItem[] } | null>(null);
  let peeking = $state<TreeItem | null>(null);
  let selected = $state<string | null>(null);
  let renaming = $state<string | null>(null);
  let dropOn = $state<string | null>(null);
  let folderMenuBtn = $state<HTMLButtonElement>();

  let here = $derived(stack[stack.length - 1]);
  let online = $derived(offline.net.online);
  // Top-level lists (favorites, shared, archived) aren't folders you can add to.
  let canAdd = $derived(online && (here.id !== null ? here.role !== "viewer" : tab === "mine"));
  let ownFolder = $derived(here.id !== null && here.role === "owner" && online);

  const tabTitle: Record<Tab, Parameters<typeof t>[0]> = {
    mine: "nav.mine",
    favorites: "nav.favorites",
    shared: "nav.shared",
    offline: "nav.offline",
    archived: "nav.archived",
  };
  const crumbName = (c: Crumb, i: number) => (i === 0 ? t(tabTitle[tab]) : c.name);

  function apply(loc: GalleryLoc) {
    tab = loc.tab;
    stack = loc.stack;
    rememberGallery(galleryHref(loc));
  }

  // Shows what the URL names, on load and on every navigation: Back and
  // Forward, links, and moves within the gallery.
  let syncSeq = 0;
  function sync() {
    const at = parseGalleryPath(location.pathname);
    if (!at) return;
    const seq = ++syncSeq;
    resolving = false;
    resolveError = "";
    peeking = null;
    if ("tab" in at) return apply({ tab: at.tab, stack: [homes[at.tab]] });
    const saved = savedLoc(history.state, at.folder);
    if (saved) return apply(saved);
    resolving = true;
    api
      .folderTrail(at.folder)
      .then((tr) => {
        if (seq !== syncSeq) return;
        const home = tr.own ? "mine" : "shared";
        const loc: GalleryLoc = { tab: home, stack: [homes[home], ...tr.trail] };
        apply(loc);
        history.replaceState({ ...history.state, gallery: loc }, "");
      })
      .catch((e) => {
        if (seq !== syncSeq) return;
        stack = [homes[tab]];
        resolveError = !offline.net.online
          ? t("gallery.folderNotKept")
          : e instanceof HttpError && e.status === 404
            ? t("gallery.folderMissing")
            : String(e);
      })
      .finally(() => seq === syncSeq && (resolving = false));
  }
  $effect(() => {
    void nav.seq;
    untrack(sync);
  });

  // Moves within the gallery, as a new history entry; the trail that led
  // there goes with it.
  function navigate(loc: GalleryLoc) {
    const href = galleryHref(loc);
    go(href, { state: { gallery: $state.snapshot(loc) }, replace: href === location.pathname });
  }

  // What this device keeps, newest first; read without the network.
  let keptItems = $derived(
    Object.values(offline.index.pages)
      .sort((a, b) => b.usedAt.localeCompare(a.usedAt))
      .map(
        (p): TreeItem => ({
          id: p.id,
          kind: "page",
          name: p.name,
          slug: "",
          version: p.versions.at(-1),
          updatedAt: p.updatedAt,
          role: p.role,
          shared: false,
        }),
      ),
  );

  let loadSeq = 0;
  $effect(() => {
    const crumb = stack[stack.length - 1];
    const v = library.version;
    if (resolving || resolveError) return;
    if (tab === "offline") {
      items = keptItems;
      loading = false;
      error = "";
      return;
    }
    const seq = ++loadSeq;
    // A change to what is shown reloads quietly; a new place shows loading.
    untrack(() => {
      if (!items.length || lastPlace !== placeKey(crumb)) loading = true;
      lastPlace = placeKey(crumb);
    });
    error = "";
    void v;
    const load =
      crumb.id !== null
        ? api.tree(crumb.id)
        : tab === "favorites"
          ? api.favorites()
          : tab === "shared"
            ? api.shared()
            : tab === "archived"
              ? api.archived()
              : api.tree(null);
    load
      .then((d) => {
        if (seq === loadSeq) items = d;
      })
      .catch((e) => {
        if (seq !== loadSeq) return;
        error = offline.net.online ? String(e) : t("gallery.listNotKept");
      })
      .finally(() => seq === loadSeq && (loading = false));
  });
  let lastPlace = "";
  const placeKey = (c: Crumb) => `${tab}:${c.id}`;

  const byFav = (a: TreeItem, b: TreeItem) => Number(!!b.favorite) - Number(!!a.favorite);
  let folders = $derived(items.filter((i) => i.kind === "folder").sort(byFav));
  let pages = $derived(items.filter((i) => i.kind !== "folder").sort(byFav));

  // A folder just made from the sidebar: offer its name at once.
  $effect(() => {
    const id = library.renaming;
    if (id && items.some((i) => i.id === id)) {
      renaming = id;
      library.renaming = null;
    }
  });

  function open(it: TreeItem) {
    if (tab === "archived") return;
    if (it.kind === "folder") navigate({ tab, stack: [...stack, { id: it.id, name: it.name, role: it.role }] });
    else go(itemHref(it));
  }

  function goTo(i: number) {
    if (i < stack.length - 1) navigate({ tab, stack: stack.slice(0, i + 1) });
  }

  async function newFolder() {
    try {
      const { id } = await api.createFolder(t("gallery.newFolderName"), here.id);
      library.renaming = id;
      changed();
    } catch (e) {
      toastError(e);
    }
  }

  function itemMenu(it: TreeItem, anchor: HTMLElement) {
    selected = it.id;
    const own = it.role === "owner";
    const edit = it.role !== "viewer";
    const list: MenuItem[] = [
      { label: t("menu.open"), icon: "external", kbd: "↵", run: () => open(it) },
      ...(it.kind === "page" ? [{ label: t("gallery.peek"), icon: "eye" as const, kbd: t("kbd.space"), run: () => (peeking = it) }] : []),
      {
        label: it.favorite ? t("menu.unstar") : t("menu.star"),
        icon: "star",
        kbd: "S",
        run: () => toggleFavorite(it),
      },
      "separator",
      ...(edit && online ? [{ label: t("menu.rename"), icon: "pen" as const, kbd: "R", run: () => (renaming = it.id) }] : []),
      ...(edit && online ? [{ label: t("menu.move"), icon: "move" as const, kbd: "M", run: () => (moving = it) }] : []),
      ...(own && online
        ? [
            {
              label: t("menu.share"),
              icon: "people" as const,
              run: () => (sharing = { kind: it.kind, id: it.id, name: it.name, version: it.version }),
            },
          ]
        : []),
      ...(own && online && it.kind === "folder"
        ? [{ label: t("menu.conventions"), icon: "sliders" as const, run: () => (conventionsFor = { id: it.id, name: it.name }) }]
        : []),
      { label: t("menu.copyLink"), icon: "link", run: () => copyLink(it) },
      ...(own && online ? ["separator" as const, { label: t("menu.archive"), icon: "archive" as const, danger: true, run: () => archiveItem(it) }] : []),
    ];
    menu = { it, anchor, items: list };
  }

  function folderMenu() {
    if (!folderMenuBtn || here.id === null) return;
    const f: TreeItem = { id: here.id, kind: "folder", name: here.name, slug: "", updatedAt: "", role: here.role, shared: false };
    menu = {
      it: null,
      anchor: folderMenuBtn,
      items: [
        { label: t("menu.conventions"), icon: "sliders", run: () => (conventionsFor = { id: f.id, name: f.name }) },
        { label: t("menu.copyLink"), icon: "link", run: () => copyLink(f) },
      ],
    };
  }

  function rename(it: TreeItem, name: string | null) {
    renaming = null;
    if (name !== null) renameItem(it, name);
  }

  async function removeOffline(it: TreeItem) {
    try {
      await offline.remove(it.id);
      toast(t("toast.removedOffline", { name: it.name }), { icon: "device" });
    } catch (e) {
      toastError(e);
    }
  }

  // Dragging an item onto a folder (a tile, a row, a crumb, the sidebar).
  function dragOver(e: DragEvent, f: { id: string | null }) {
    if (!canDropOn(f.id)) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    dropOn = f.id ?? "root";
  }
  async function drop(e: DragEvent, f: { id: string | null; name: string }) {
    const d = library.dragging;
    dropOn = null;
    if (!d || !canDropOn(f.id)) return;
    e.preventDefault();
    endDrag();
    await moveItem(d, f, d.parent);
  }

  setGallery({
    get tab() {
      return tab;
    },
    get parent() {
      return here.id;
    },
    get renaming() {
      return renaming;
    },
    get dropOn() {
      return dropOn;
    },
    get selected() {
      return selected;
    },
    open,
    menu: itemMenu,
    peek: (it) => {
      selected = it.id;
      peeking = it;
    },
    star: (it) => toggleFavorite(it),
    rename,
    restore: (it) => restoreItem(it),
    removeOffline,
    dragStart: (e, it, parent) => startDrag(e, it, parent),
    dragOver,
    dragLeave: (f) => dropOn === f.id && (dropOn = null),
    drop,
  });

  // Keyboard: arrows move between items, Enter opens, Space previews, S
  // stars, R renames, M moves, G and L switch the layout.
  function keys(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
    const target = e.target as HTMLElement;
    if (target.closest("input, textarea, select, [contenteditable], [role=menu], [role=dialog]")) return;
    if (menu || sharing || moving || conventionsFor) return;
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    const code = e.code;
    if (k === "/") {
      e.preventDefault();
      library.palette = true;
      return;
    }
    if (code === "KeyG" || k === "g") return setLayout("grid");
    if (code === "KeyL" || k === "l") return setLayout("list");
    const all = [...document.querySelectorAll<HTMLElement>("#gallery-items [data-item]")];
    const cur = target.closest<HTMLElement>("[data-item]");
    const it = cur ? findItem(cur.dataset.item!) : null;
    if (peeking && (k === "ArrowDown" || k === "ArrowRight" || k === "ArrowUp" || k === "ArrowLeft")) {
      e.preventDefault();
      const next = stepPage(peeking, k === "ArrowDown" || k === "ArrowRight" ? 1 : -1);
      if (next) peeking = next;
      return;
    }
    if (it) {
      if (k === " " && it.kind === "page" && tab !== "archived") {
        e.preventDefault();
        peeking = peeking?.id === it.id ? null : it;
        return;
      }
      if (code === "KeyS" || k === "s") return toggleFavorite(it);
      if ((code === "KeyR" || k === "r") && it.role !== "viewer" && online) {
        e.preventDefault();
        renaming = it.id;
        return;
      }
      if ((code === "KeyM" || k === "m") && it.role !== "viewer" && online) return void (moving = it);
    }
    if (!["ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight"].includes(k)) return;
    if (library.layout === "list" && (k === "ArrowLeft" || k === "ArrowRight")) return; // folders open and close
    e.preventDefault();
    if (!all.length) return;
    if (!cur) return focusItem(all[0]);
    const i = all.indexOf(cur);
    let n = i;
    const rtl = getComputedStyle(cur).direction === "rtl";
    if (library.layout === "list" || k === "ArrowLeft" || k === "ArrowRight") {
      const fwd = k === "ArrowDown" || (k === "ArrowRight") !== rtl;
      n = i + (fwd ? 1 : -1);
    } else {
      const x = cur.getBoundingClientRect().left;
      const dir = k === "ArrowDown" ? 1 : -1;
      for (let j = i + dir; j >= 0 && j < all.length; j += dir) {
        if (Math.abs(all[j].getBoundingClientRect().left - x) < 6) {
          n = j;
          break;
        }
      }
    }
    const el = all[Math.max(0, Math.min(all.length - 1, n))];
    focusItem(el);
  }

  function focusItem(el: HTMLElement) {
    const f = el.matches("[tabindex]") ? el : el.querySelector<HTMLElement>("[tabindex='0'], a[href]");
    f?.focus();
    selected = el.dataset.item ?? null;
  }

  function findItem(id: string): TreeItem | null {
    return items.find((x) => x.id === id) ?? null;
  }

  function stepPage(from: TreeItem, d: number): TreeItem | null {
    const i = pages.findIndex((p) => p.id === from.id);
    return pages[i + d] ?? null;
  }

  let count = $derived(items.length);
  let emptyText = $derived(
    tab === "favorites" && here.id === null
      ? t("gallery.emptyFavorites")
      : tab === "shared" && here.id === null
        ? t("gallery.emptyShared")
        : tab === "archived"
          ? t("gallery.emptyArchived")
          : tab === "offline"
            ? t("gallery.emptyOffline")
            : t("gallery.empty"),
  );
</script>

<svelte:window onkeydown={keys} />

<div class="bar">
  <button class="icon-btn burger" aria-label={t("app.menu")} onclick={() => (library.navOpen = true)}><Icon name="menu" size={18} /></button>
  <nav class="crumbs" aria-label={t("gallery.path")}>
    {#each stack as c, i (i)}
      {#if i > 0}<Icon name="chevron-right" size={12} class="sep" />{/if}
      {#if i === stack.length - 1}
        <h1 class="cur" dir="auto" aria-current="page">{crumbName(c, i)}</h1>
      {:else}
        <button
          class="crumb"
          class:drop={dropOn === (c.id ?? "root")}
          dir="auto"
          onclick={() => goTo(i)}
          ondragover={(e) => (c.id !== null || tab === "mine") && dragOver(e, c)}
          ondragleave={() => (dropOn = null)}
          ondrop={(e) => drop(e, { id: c.id, name: crumbName(c, i) })}>{crumbName(c, i)}</button
        >
      {/if}
    {/each}
    {#if !loading && !resolving}<span class="n mono" aria-label={t("gallery.count", { n: count })}>{fmtNumber(count)}</span>{/if}
  </nav>
  <span class="sp"></span>
  {#if ownFolder}
    <button
      class="btn hide-s"
      onclick={() => here.id && (sharing = { kind: "folder", id: here.id, name: here.name })}
      title={t("menu.share")}><Icon name="people" size={15} />{t("gallery.share")}</button
    >
    <button
      bind:this={folderMenuBtn}
      class="icon-btn"
      aria-label={t("gallery.folderActions")}
      aria-haspopup="menu"
      aria-expanded="false"
      onclick={folderMenu}><Icon name="more" /></button
    >
  {/if}
  <div class="seg" role="group" aria-label={t("gallery.layout")}>
    <i class:list={library.layout === "list"}></i>
    <button aria-pressed={library.layout === "grid"} aria-label={t("gallery.grid")} title={t("gallery.gridHint")} onclick={() => setLayout("grid")}
      ><Icon name="grid" size={15} /></button
    >
    <button aria-pressed={library.layout === "list"} aria-label={t("gallery.list")} title={t("gallery.listHint")} onclick={() => setLayout("list")}
      ><Icon name="list" size={15} /></button
    >
  </div>
  {#if canAdd}
    <button class="btn hide-s" onclick={newFolder}><Icon name="folder-plus" size={15} />{t("gallery.folder")}</button>
    <a class="btn primary" href={here.id ? `/new/${here.id}` : "/new"}><Icon name="plus" size={14} stroke={2} />{t("gallery.newPage")}</a>
  {/if}
</div>

<div class="content" id="gallery-items">
  {#if resolveError}
    <div class="empty"><Icon name="folder" size={28} /><p>{resolveError}</p></div>
  {:else if resolving || (loading && !items.length)}
    <div class="grid skeleton" aria-busy="true" aria-label={t("common.loading")}>
      {#each Array(8) as _, i (i)}<div><div class="sk-frame"></div><div class="sk-line"></div><div class="sk-line short"></div></div>{/each}
    </div>
  {:else if error}
    <div class="empty"><Icon name="alert" size={28} /><p class="error">{error}</p></div>
  {:else if items.length === 0}
    <div class="empty">
      <Icon name={tab === "archived" ? "archive" : tab === "favorites" ? "star" : "page"} size={28} />
      <p>{emptyText}</p>
      {#if canAdd}<a class="link" href={here.id ? `/new/${here.id}` : "/new"}>{t("gallery.publish")}</a>{/if}
    </div>
  {:else if library.layout === "grid"}
    {#if folders.length}
      <div class="folders">
        {#each folders as it, i (it.id)}<ItemTile {it} index={i} />{/each}
      </div>
    {/if}
    {#if pages.length}
      <div class="grid">
        {#each pages as it, i (it.id)}<ItemTile {it} index={i + folders.length} />{/each}
      </div>
    {/if}
  {:else}
    <div class="list" role="treegrid" aria-label={crumbName(here, stack.length - 1)}>
      <div class="lh" role="row">
        <span role="columnheader">{t("gallery.colName")}</span>
        <span role="columnheader">{t("gallery.colShared")}</span>
        <span role="columnheader">{t("gallery.colUpdated")}</span>
        <span role="columnheader">{t("gallery.colVersion")}</span>
        <span role="columnheader"><span class="sr-only">{t("gallery.colActions")}</span></span>
      </div>
      {#each [...folders, ...pages] as it (it.id)}<ItemRow {it} parent={here.id} />{/each}
    </div>
  {/if}
</div>

{#if menu}
  <Menu anchor={menu.anchor} items={menu.items} label={menu.it ? t("gallery.actionsFor", { name: menu.it.name }) : t("gallery.folderActions")} onclose={() => (menu = null)} />
{/if}

{#if peeking}
  <Peek
    it={peeking}
    onclose={() => (peeking = null)}
    onstep={(d) => {
      const n = peeking && stepPage(peeking, d);
      if (n) peeking = n;
    }}
  />
{/if}

{#if sharing}
  <ShareDialog
    kind={sharing.kind}
    id={sharing.id}
    name={sharing.name}
    version={sharing.version}
    onclose={(c) => {
      sharing = null;
      if (c) changed();
    }}
  />
{/if}

{#if conventionsFor}
  <ConventionsDialog
    id={conventionsFor.id}
    name={conventionsFor.name}
    onclose={(c) => {
      conventionsFor = null;
      if (c) changed();
    }}
  />
{/if}

{#if moving}
  <MoveDialog
    item={moving}
    start={stack}
    onclose={(moved) => {
      moving = null;
      if (moved) changed();
    }}
  />
{/if}

<style>
  .bar {
    position: sticky;
    inset-block-start: 0;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 8px;
    min-block-size: 56px;
    padding-inline: 24px;
    border-block-end: 1px solid var(--line);
    background: color-mix(in srgb, var(--bg) 88%, transparent);
    backdrop-filter: blur(10px);
  }
  .burger {
    display: none;
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 2px;
    min-inline-size: 0;
    font-size: var(--fs-lg);
  }
  .crumbs :global(.sep) {
    color: var(--mu-2);
  }
  .crumb {
    padding-block: 3px;
    padding-inline: 6px;
    border-radius: 6px;
    color: var(--mu);
    white-space: nowrap;
    max-inline-size: 180px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .crumb:hover {
    background: var(--raise);
    color: var(--tx);
  }
  .crumb.drop {
    background: var(--ac-a);
    color: var(--tx);
    box-shadow: inset 0 0 0 1px var(--ac);
  }
  .cur {
    font-size: var(--fs-lg);
    font-weight: 600;
    padding-inline: 6px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-inline-size: 0;
  }
  .crumbs > .crumb:first-child + .cur,
  .crumbs > .cur:first-child {
    padding-inline-start: 0;
  }
  .n {
    color: var(--mu-2);
    margin-inline-start: 4px;
  }
  .sp {
    flex: 1;
  }
  .seg {
    position: relative;
    display: flex;
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
    overflow: hidden;
    flex: none;
  }
  .seg button {
    position: relative;
    z-index: 1;
    inline-size: 34px;
    block-size: 28px;
    display: grid;
    place-items: center;
    color: var(--mu);
    transition: color var(--fast);
  }
  .seg button[aria-pressed="true"] {
    color: var(--tx);
  }
  .seg i {
    position: absolute;
    inset-block: 0;
    inset-inline-start: 0;
    inline-size: 34px;
    background: var(--raise-2);
    transition: transform 0.28s var(--spring);
  }
  .seg i.list {
    transform: translateX(34px);
  }
  :global([dir="rtl"]) .seg i.list {
    transform: translateX(-34px);
  }
  .content {
    flex: 1;
    padding-block: 22px 80px;
    padding-inline: 24px;
  }
  .folders {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 10px 18px;
    margin-block-end: 26px;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 26px 18px;
  }
  .list {
    border-block-start: 1px solid var(--line);
  }
  .lh {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 150px 92px 44px 64px;
    gap: 14px;
    align-items: center;
    block-size: 32px;
    padding-inline: 8px;
    color: var(--mu-2);
    font-size: var(--fs-xs);
    border-block-end: 1px solid var(--line);
  }
  .empty {
    display: grid;
    justify-items: center;
    gap: 10px;
    text-align: center;
    color: var(--mu);
    padding-block: 90px;
  }
  .empty :global(.icon) {
    color: var(--mu-2);
  }
  .skeleton .sk-frame,
  .skeleton .sk-line {
    border-radius: 7px;
    background: linear-gradient(100deg, var(--raise) 30%, var(--raise-2) 50%, var(--raise) 70%);
    background-size: 300% 100%;
    animation: shim 1.3s linear infinite;
  }
  .skeleton .sk-frame {
    aspect-ratio: 16 / 10;
  }
  .skeleton .sk-line {
    block-size: 11px;
    margin-block-start: 10px;
    inline-size: 80%;
  }
  .skeleton .sk-line.short {
    inline-size: 45%;
    margin-block-start: 7px;
  }
  @keyframes shim {
    from {
      background-position: 100% 0;
    }
    to {
      background-position: 0 0;
    }
  }
  @media (max-width: 860px) {
    .bar {
      padding-inline: 10px;
      gap: 6px;
    }
    .burger {
      display: inline-grid;
    }
    .content {
      padding-block: 16px 80px;
      padding-inline: 14px;
    }
    .grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 22px 12px;
    }
    .folders {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 10px 12px;
    }
    .lh {
      grid-template-columns: minmax(0, 1fr) auto 34px;
    }
    .lh > :nth-child(3),
    .lh > :nth-child(4) {
      display: none;
    }
    .hide-s {
      display: none;
    }
  }
</style>
