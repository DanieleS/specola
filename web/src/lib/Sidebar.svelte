<script lang="ts">
  // The sidebar: where you are (your pages, shared with you, on this device,
  // archived), your favorites, and your folders as a tree that opens in
  // place. A phone shows it as a drawer. Items can be dragged onto its
  // folders to move them.
  import { untrack } from "svelte";
  import { api, type TreeItem } from "./api";
  import { t } from "./i18n.svelte";
  import { canDropOn, changed, endDrag, itemHref, library, moveItem } from "./library.svelte";
  import Logo from "./Logo.svelte";
  import * as offline from "./offline.svelte";
  import { nav, navigate } from "./router.svelte";
  import Icon, { type IconName } from "./ui/Icon.svelte";
  import Menu from "./ui/Menu.svelte";
  import Thumb from "./ui/Thumb.svelte";
  import { toastError } from "./ui/toast.svelte";

  let { email, onlogout }: { email: string; onlogout: () => void } = $props();

  let favorites = $state<TreeItem[]>([]);
  let roots = $state<TreeItem[]>([]);
  // A folder's children once opened, by its id.
  let children = $state<Record<string, TreeItem[]>>({});
  let open = $state<Record<string, boolean>>({});
  let accountBtn = $state<HTMLButtonElement>();
  let accountMenu = $state(false);
  let dropOn = $state<string | null>(null);

  const MAX_FAVS = 8;

  // Read again whenever the library changes (and on the first render).
  $effect(() => {
    void library.version;
    if (!offline.net.online) return;
    untrack(load);
  });

  async function load() {
    try {
      const [f, r] = await Promise.all([api.favorites(), api.tree(null)]);
      favorites = f;
      roots = r.filter((x) => x.kind === "folder");
      for (const id of Object.keys(open)) if (open[id]) await loadChildren(id);
    } catch {
      // The gallery says what went wrong; the sidebar just stays as it was.
    }
  }

  async function loadChildren(id: string) {
    try {
      children[id] = await api.tree(id);
    } catch (e) {
      toastError(e);
    }
  }

  async function toggle(id: string) {
    open[id] = !open[id];
    if (open[id] && !children[id]) await loadChildren(id);
  }

  function close() {
    library.navOpen = false;
  }

  const path = $derived(nav.path);
  const here = (href: string) => (href === "/" ? path === "/" : path === href || path.startsWith(href + "/"));

  const navItems: { href: string; icon: IconName; key: Parameters<typeof t>[0]; when?: () => boolean }[] = [
    { href: "/", icon: "home", key: "nav.mine" },
    { href: "/shared", icon: "people", key: "nav.shared" },
    { href: "/favorites", icon: "star", key: "nav.favorites" },
    { href: "/offline", icon: "device", key: "nav.offline", when: () => offline.supported },
    { href: "/archived", icon: "archive", key: "nav.archived" },
  ];

  function over(e: DragEvent, id: string | null) {
    if (!canDropOn(id)) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    dropOn = id ?? "root";
  }
  async function drop(e: DragEvent, dest: { id: string | null; name: string }) {
    const d = library.dragging;
    dropOn = null;
    if (!d || !canDropOn(dest.id)) return;
    e.preventDefault();
    endDrag();
    await moveItem(d, dest, d.parent);
    if (dest.id && open[dest.id]) await loadChildren(dest.id);
  }

  async function newFolder() {
    try {
      const { id } = await api.createFolder(t("gallery.newFolderName"), null);
      library.renaming = id;
      changed();
      navigate("/");
    } catch (e) {
      toastError(e);
    }
  }
</script>

{#snippet folderRow(f: TreeItem, depth: number)}
  {@const href = itemHref(f)}
  <div class="row" class:drop={dropOn === f.id} style:--depth={depth}>
    <button
      class="tw"
      class:open={open[f.id]}
      aria-label={open[f.id] ? t("sidebar.collapse", { name: f.name }) : t("sidebar.expand", { name: f.name })}
      aria-expanded={!!open[f.id]}
      onclick={() => toggle(f.id)}><Icon name="chevron-right" size={12} stroke={2.4} /></button
    >
    <a
      class="ni"
      class:on={here(href)}
      {href}
      onclick={close}
      ondragover={(e) => over(e, f.id)}
      ondragleave={() => (dropOn = null)}
      ondrop={(e) => drop(e, { id: f.id, name: f.name })}
      aria-current={here(href) ? "page" : undefined}><span class="x" dir="auto">{f.name}</span></a
    >
  </div>
  {#if open[f.id]}
    <div class="kids">
      {#each children[f.id] ?? [] as c (c.id)}
        {#if c.kind === "folder"}
          {@render folderRow(c, depth + 1)}
        {:else}
          <a class="ni leaf" style:--depth={depth + 1} href={itemHref(c)} onclick={close} class:on={here(itemHref(c))}
            ><span class="x" dir="auto">{c.name}</span></a
          >
        {/if}
      {:else}
        <span class="ni leaf none" style:--depth={depth + 1}>{children[f.id] ? t("sidebar.emptyFolder") : t("common.loading")}</span>
      {/each}
    </div>
  {/if}
{/snippet}

<aside class="side" class:open={library.navOpen} aria-label={t("sidebar.label")}>
  <div class="top">
    <a class="brand" href="/" onclick={close}><Logo class="logo" />Specola</a>
    <button class="search" onclick={() => ((library.palette = true), close())}>
      <Icon name="search" size={14} stroke={2} />
      <span>{t("sidebar.search")}</span>
      <kbd>⌘K</kbd>
    </button>
  </div>

  <nav class="scroll">
    {#each navItems.filter((n) => !n.when || n.when()) as n (n.href)}
      <a
        class="ni"
        class:on={here(n.href) && (n.href !== "/" || path === "/")}
        class:drop={n.href === "/" && dropOn === "root"}
        href={n.href}
        onclick={close}
        aria-current={here(n.href) ? "page" : undefined}
        ondragover={n.href === "/" ? (e) => over(e, null) : undefined}
        ondragleave={() => (dropOn = null)}
        ondrop={n.href === "/" ? (e) => drop(e, { id: null, name: t("nav.mine") }) : undefined}
      >
        <Icon name={n.icon} size={15} />
        <span class="x">{t(n.key)}</span>
      </a>
    {/each}

    {#if favorites.length}
      <div class="sh"><span>{t("sidebar.favorites")}</span></div>
      {#each favorites.slice(0, MAX_FAVS) as f (f.kind + f.id)}
        <a class="ni" href={itemHref(f)} onclick={close} class:on={here(itemHref(f))}>
          {#if f.kind === "folder"}
            <Icon name="folder" size={15} />
          {:else}
            <span class="mini"><Thumb id={f.id} name={f.name} thumb={f.thumb} small /></span>
          {/if}
          <span class="x" dir="auto">{f.name}</span>
        </a>
      {/each}
      {#if favorites.length > MAX_FAVS}
        <a class="ni more" href="/favorites" onclick={close}>{t("sidebar.allFavorites", { n: favorites.length })}</a>
      {/if}
    {/if}

    <div class="sh">
      <span>{t("sidebar.folders")}</span>
      {#if offline.net.online}
        <button class="icon-btn add" aria-label={t("gallery.newFolder")} title={t("gallery.newFolder")} onclick={newFolder}
          ><Icon name="plus" size={14} stroke={2} /></button
        >
      {/if}
    </div>
    {#each roots as f (f.id)}
      {@render folderRow(f, 0)}
    {:else}
      <span class="ni none">{t("sidebar.noFolders")}</span>
    {/each}
  </nav>

  <div class="foot">
    {#if !offline.net.online}<span class="badge warn" title={t("app.offlineHint")}>{t("common.offline")}</span>{/if}
    <button
      bind:this={accountBtn}
      class="account"
      class:open={accountMenu}
      aria-haspopup="menu"
      aria-expanded="false"
      onclick={() => (accountMenu = !accountMenu)}
    >
      <span class="ava" aria-hidden="true">{(email || "?")[0].toUpperCase()}</span>
      <span class="x">{email}</span>
      <Icon name="more" size={15} />
    </button>
  </div>
</aside>
<div class="backdrop" class:open={library.navOpen} role="presentation" onclick={close}></div>

{#if accountMenu && accountBtn}
  <Menu
    anchor={accountBtn}
    align="start"
    label={t("sidebar.account")}
    onclose={() => (accountMenu = false)}
    items={[
      { heading: email },
      { label: t("nav.settings"), icon: "sliders", href: "/settings", attrs: { "data-nav": "settings" } },
      { label: t("nav.connect"), icon: "plug", href: "/connect" },
      "separator",
      { label: t("nav.logout"), icon: "logout", run: onlogout },
    ]}
  />
{/if}

<style>
  .side {
    display: flex;
    flex-direction: column;
    min-block-size: 0;
    block-size: 100dvh;
    position: sticky;
    inset-block-start: 0;
    background: var(--side);
    border-inline-end: 1px solid var(--line);
  }
  .top {
    padding-block: 12px 6px;
    padding-inline: 10px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 9px;
    font-weight: 600;
    font-size: var(--fs-lg);
    padding-block: 4px 12px;
    padding-inline: 8px;
  }
  .brand :global(.logo) {
    inline-size: 20px;
    block-size: 20px;
    color: var(--ac);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 8px;
    inline-size: 100%;
    block-size: 32px;
    padding-inline: 9px;
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
    color: var(--mu);
    transition:
      border-color var(--fast),
      color var(--fast);
  }
  .search:hover {
    border-color: var(--ctl);
    color: var(--tx);
  }
  .search span {
    flex: 1;
  }
  .scroll {
    overflow-y: auto;
    flex: 1;
    padding-block: 4px 12px;
    padding-inline: 10px;
  }
  .ni {
    display: flex;
    align-items: center;
    gap: 9px;
    inline-size: 100%;
    min-block-size: 30px;
    padding-block: 0;
    padding-inline: calc(8px + var(--depth, 0) * 14px) 8px;
    border-radius: 7px;
    color: var(--mu);
    transition:
      background var(--fast),
      color var(--fast);
  }
  a.ni:hover {
    background: var(--raise);
    color: var(--tx);
  }
  .ni.on {
    background: var(--raise-2);
    color: var(--tx);
  }
  .ni.drop,
  .row.drop .ni {
    background: var(--ac-a);
    color: var(--tx);
    box-shadow: inset 0 0 0 1px var(--ac);
  }
  .ni.leaf {
    padding-inline-start: calc(34px + var(--depth, 0) * 14px);
    min-block-size: 28px;
  }
  .ni.none {
    color: var(--mu-2);
    font-size: var(--fs-xs);
  }
  .ni.more {
    color: var(--mu-2);
    font-size: var(--fs-xs);
  }
  .x {
    flex: 1;
    min-inline-size: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row {
    display: flex;
    align-items: center;
    position: relative;
  }
  .row .ni {
    padding-inline-start: calc(30px + var(--depth, 0) * 14px);
  }
  .tw {
    position: absolute;
    inset-inline-start: calc(8px + var(--depth, 0) * 14px);
    z-index: 1;
    display: grid;
    place-items: center;
    inline-size: 18px;
    block-size: 18px;
    border-radius: 4px;
    color: var(--mu-2);
    transition: transform var(--med) var(--ease);
  }
  .tw:hover {
    background: var(--raise-2);
    color: var(--tx);
  }
  .tw.open {
    transform: rotate(90deg);
  }
  :global([dir="rtl"]) .tw.open {
    transform: rotate(-90deg);
  }
  .kids {
    animation: kids-in var(--med) var(--ease);
  }
  .sh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: var(--fs-xs);
    color: var(--mu-2);
    padding-block: 16px 4px;
    padding-inline: 8px;
    font-weight: 500;
  }
  .add {
    inline-size: 22px;
    block-size: 22px;
  }
  .mini {
    position: relative;
    inline-size: 22px;
    block-size: 15px;
    border-radius: 3px;
    overflow: hidden;
    border: 1px solid var(--line-2);
    flex: none;
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 8px;
    border-block-start: 1px solid var(--line);
    padding-block: 8px;
    padding-inline: 10px;
  }
  .account {
    display: flex;
    align-items: center;
    gap: 9px;
    flex: 1;
    min-inline-size: 0;
    min-block-size: 36px;
    padding-inline: 6px;
    border-radius: var(--radius);
    color: var(--mu);
    font-size: var(--fs-sm);
  }
  .account:hover,
  .account.open {
    background: var(--raise);
    color: var(--tx);
  }
  .ava {
    inline-size: 24px;
    block-size: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ac);
    color: var(--on-ac);
    font-size: 11px;
    font-weight: 600;
    flex: none;
  }
  .backdrop {
    display: none;
  }
  @keyframes kids-in {
    from {
      opacity: 0;
      transform: translateY(-4px);
    }
  }
  @media (max-width: 860px) {
    .side {
      position: fixed;
      z-index: 65;
      inset-block: 0;
      inset-inline-start: 0;
      inline-size: min(300px, 86vw);
      transform: translateX(-102%);
      transition: transform 0.3s var(--ease);
    }
    :global([dir="rtl"]) .side {
      transform: translateX(102%);
    }
    .side.open,
    :global([dir="rtl"]) .side.open {
      transform: none;
    }
    .backdrop.open {
      display: block;
      position: fixed;
      inset: 0;
      z-index: 64;
      background: var(--scrim);
      animation: fade 0.2s;
    }
    .ni {
      min-block-size: 42px;
    }
    .ni.leaf {
      min-block-size: 38px;
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
</style>
