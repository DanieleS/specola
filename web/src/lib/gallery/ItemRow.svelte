<script lang="ts">
  // One row of the list. A folder opens in place, its contents indented
  // below it, without leaving where you are; a double click goes into it.
  import ItemRow from "./ItemRow.svelte";
  import { api, type TreeItem } from "../api";
  import { fmtDate, fmtRelative, t } from "../i18n.svelte";
  import { isNew, itemHref, library } from "../library.svelte";
  import * as offline from "../offline.svelte";
  import Icon from "../ui/Icon.svelte";
  import ShareSummary from "../ui/ShareSummary.svelte";
  import Thumb from "../ui/Thumb.svelte";
  import { toastError } from "../ui/toast.svelte";
  import { gallery } from "./context";
  import RenameInput from "./RenameInput.svelte";

  let { it, depth = 0, parent }: { it: TreeItem; depth?: number; parent: string | null } = $props();
  const g = gallery();

  let open = $state(false);
  let kids = $state<TreeItem[] | null>(null);
  let menuBtn = $state<HTMLButtonElement>();
  let archived = $derived(g.tab === "archived");
  let canDrag = $derived(!archived && g.tab !== "offline" && it.role !== "viewer" && offline.net.online);

  async function load() {
    try {
      const all = await api.tree(it.id);
      kids = [...all.filter((x) => x.kind === "folder"), ...all.filter((x) => x.kind !== "folder")];
    } catch (e) {
      toastError(e);
    }
  }

  async function toggle(e?: Event) {
    e?.stopPropagation();
    open = !open;
    if (open && !kids) await load();
  }

  // Read again when the library changes while it is open.
  $effect(() => {
    void library.version;
    if (open) load();
  });

  function click(e: MouseEvent) {
    if (g.renaming === it.id || archived) return;
    if (it.kind === "folder") {
      if (e.detail === 2) g.open(it);
      else toggle();
    } else g.open(it);
  }

  function key(e: KeyboardEvent) {
    if (e.target !== e.currentTarget) return;
    if (e.key === "Enter") g.open(it);
    if (it.kind === "folder") {
      const rtl = getComputedStyle(e.currentTarget as Element).direction === "rtl";
      const fwd = rtl ? "ArrowLeft" : "ArrowRight";
      const back = rtl ? "ArrowRight" : "ArrowLeft";
      if (e.key === fwd && !open) (e.preventDefault(), toggle());
      if (e.key === back && open) (e.preventDefault(), toggle());
    }
  }
</script>

<div
  class="r"
  class:sel={g.selected === it.id}
  class:drop={g.dropOn === it.id}
  data-item={it.id}
  data-kind={it.kind}
  role="row"
  tabindex="0"
  aria-expanded={it.kind === "folder" ? open : undefined}
  aria-level={depth + 1}
  style:--depth={depth}
  draggable={canDrag && g.renaming !== it.id}
  onclick={click}
  onkeydown={key}
  ondragstart={(e) => g.dragStart(e, it, parent)}
  ondragover={it.kind === "folder" ? (e) => g.dragOver(e, it) : undefined}
  ondragleave={it.kind === "folder" ? () => g.dragLeave(it) : undefined}
  ondrop={it.kind === "folder" ? (e) => g.drop(e, it) : undefined}
>
  <div class="nm" role="gridcell">
    {#if it.kind === "folder"}
      <button class="tw" class:o={open} aria-label={open ? t("sidebar.collapse", { name: it.name }) : t("sidebar.expand", { name: it.name })} onclick={toggle}
        ><Icon name="chevron-right" size={12} stroke={2.4} /></button
      >
      <Icon name="folder" size={15} class="fico" />
    {:else}
      <span class="dot">{#if isNew(it)}<span class="nw" title={t("gallery.newVersion")}></span>{/if}</span>
      <span class="mini"><Thumb id={it.id} name={it.name} thumb={it.thumb} small /></span>
    {/if}
    {#if g.renaming === it.id}
      <RenameInput name={it.name} onsubmit={(n) => g.rename(it, n)} />
    {:else}
      <a class="x" href={archived ? undefined : itemHref(it)} tabindex="-1" dir="auto" onclick={(e) => e.preventDefault()}>{it.name}</a>
    {/if}
    {#if it.favorite}<span class="fav" title={t("gallery.favorite")}><Icon name="star" size={12} filled stroke={2} /></span>{/if}
  </div>
  <div class="c-share" role="gridcell">
    {#if archived && it.backendPurgeAt}
      <span class="purge" data-purge-notice>{t("gallery.purgeOn", { date: fmtDate(it.backendPurgeAt, "long") })}</span>
    {:else if g.tab !== "offline"}
      <ShareSummary people={it.people} peopleNames={it.peopleNames} isPublic={it.public} linkViews={it.linkViews} owner={it.owner} />
    {/if}
  </div>
  <div class="mono c-date" role="gridcell" title={fmtDate(it.updatedAt, "long")}>{fmtRelative(it.updatedAt)}</div>
  <div class="mono c-ver" role="gridcell">{it.version ? `v${it.version}` : ""}</div>
  <div class="acts" role="gridcell">
    {#if archived}
      <button class="btn small" onclick={(e) => (e.stopPropagation(), g.restore(it))}>{t("gallery.restore")}</button>
    {:else if g.tab === "offline"}
      <button class="btn small" onclick={(e) => (e.stopPropagation(), g.removeOffline(it))}>{t("gallery.removeOffline")}</button>
    {:else}
      <button
        class="icon-btn star"
        class:on={it.favorite}
        aria-pressed={!!it.favorite}
        aria-label={it.favorite ? t("gallery.unstar", { name: it.name }) : t("gallery.star", { name: it.name })}
        onclick={(e) => (e.stopPropagation(), g.star(it))}><Icon name="star" size={15} filled={it.favorite} /></button
      >
      <button
        bind:this={menuBtn}
        class="icon-btn"
        aria-label={t("gallery.actionsFor", { name: it.name })}
        aria-haspopup="menu"
        aria-expanded="false"
        onclick={(e) => (e.stopPropagation(), menuBtn && g.menu(it, menuBtn))}><Icon name="more" /></button
      >
    {/if}
  </div>
</div>
{#if it.kind === "folder" && open}
  <div class="kids" role="rowgroup">
    {#each kids ?? [] as k (k.id)}
      <ItemRow it={k} depth={depth + 1} parent={it.id} />
    {:else}
      <div class="r empty" style:--depth={depth + 1}>
        <span class="muted">{kids ? t("sidebar.emptyFolder") : t("common.loading")}</span>
      </div>
    {/each}
  </div>
{/if}

<style>
  .r {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 150px 92px 44px 64px;
    align-items: center;
    gap: 14px;
    min-block-size: var(--row);
    border-block-end: 1px solid var(--line);
    padding-inline: 8px;
    cursor: pointer;
    outline: none;
    transition: background 0.1s;
    animation: row-in 0.3s var(--ease) both;
  }
  .r:hover {
    background: var(--raise);
  }
  .r.sel,
  .r:focus-visible {
    background: var(--raise-2);
    box-shadow: inset 2px 0 0 var(--ac);
  }
  :global([dir="rtl"]) .r.sel,
  :global([dir="rtl"]) .r:focus-visible {
    box-shadow: inset -2px 0 0 var(--ac);
  }
  .r.drop {
    background: var(--ac-a);
    box-shadow: inset 0 0 0 1px var(--ac);
  }
  .r.empty {
    cursor: default;
    display: flex;
    padding-inline-start: calc(8px + 42px + var(--depth) * 24px);
    font-size: var(--fs-xs);
  }
  .nm {
    display: flex;
    align-items: center;
    gap: 9px;
    min-inline-size: 0;
    padding-inline-start: calc(var(--depth) * 24px);
  }
  .nm > :global(*) {
    flex: none;
  }
  .x {
    flex: 0 1 auto !important;
    min-inline-size: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .nm :global(.rename) {
    flex: 1 1 auto;
  }
  .tw {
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
  .tw.o {
    transform: rotate(90deg);
  }
  :global([dir="rtl"]) .tw.o {
    transform: rotate(-90deg);
  }
  .nm :global(.fico) {
    color: var(--mu-2);
  }
  .dot {
    inline-size: 18px;
    display: grid;
    place-items: center;
  }
  .nw {
    inline-size: 6px;
    block-size: 6px;
    border-radius: 50%;
    background: var(--ac);
  }
  .mini {
    position: relative;
    inline-size: 32px;
    block-size: 20px;
    border-radius: 3px;
    border: 1px solid var(--line-2);
    overflow: hidden;
  }
  .fav {
    color: var(--ac);
    display: inline-flex;
  }
  .c-date,
  .c-ver {
    color: var(--mu);
    white-space: nowrap;
  }
  .purge {
    font-size: var(--fs-xs);
    color: var(--bad);
  }
  .acts {
    display: flex;
    justify-content: flex-end;
    gap: 2px;
    opacity: 0;
    transition: opacity var(--fast);
  }
  .acts .icon-btn {
    inline-size: 28px;
    block-size: 28px;
  }
  .star.on {
    color: var(--ac);
  }
  .r:hover .acts,
  .r.sel .acts,
  .r:focus-within .acts {
    opacity: 1;
  }
  @media (hover: none) {
    .acts {
      opacity: 1;
    }
    .acts .star {
      display: none;
    }
  }
  .kids {
    animation: row-in var(--med) var(--ease);
  }
  @keyframes row-in {
    from {
      opacity: 0;
      transform: translateY(-3px);
    }
  }
  @media (max-width: 860px) {
    .r {
      grid-template-columns: minmax(0, 1fr) auto 34px;
      gap: 8px;
    }
    .c-date,
    .c-ver {
      display: none;
    }
  }
</style>
