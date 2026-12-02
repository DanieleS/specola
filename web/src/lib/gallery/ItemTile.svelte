<script lang="ts">
  // One item in the grid: a page as its picture with its name below, a
  // folder as a compact block (name at the start, the rest at the end).
  import type { TreeItem } from "../api";
  import { fmtDate, fmtRelative, t } from "../i18n.svelte";
  import { isNew, itemHref } from "../library.svelte";
  import * as offline from "../offline.svelte";
  import Icon from "../ui/Icon.svelte";
  import ShareSummary from "../ui/ShareSummary.svelte";
  import Thumb from "../ui/Thumb.svelte";
  import { gallery } from "./context";
  import RenameInput from "./RenameInput.svelte";

  let { it, index = 0, pending = false }: { it: TreeItem; index?: number; pending?: boolean } = $props();
  const g = gallery();

  let archived = $derived(g.tab === "archived");
  let canDrag = $derived(!archived && g.tab !== "offline" && it.role !== "viewer" && offline.net.online);
  let menuBtn = $state<HTMLButtonElement>();
  let starPop = $state(false);

  function star(e: Event) {
    e.stopPropagation();
    e.preventDefault();
    starPop = false;
    requestAnimationFrame(() => (starPop = true));
    g.star(it);
  }

  function key(e: KeyboardEvent) {
    if (e.target !== e.currentTarget) return;
    if (e.key === "Enter") {
      e.preventDefault();
      g.open(it);
    }
  }
</script>

{#if it.kind === "folder"}
  <div
    class="folder"
    class:sel={g.selected === it.id}
    class:drop={g.dropOn === it.id}
    data-item={it.id}
    data-kind="folder"
    role="link"
    tabindex="0"
    aria-label={t("gallery.folderLabel", { name: it.name })}
    style:--i={index}
    draggable={canDrag && g.renaming !== it.id}
    onclick={() => g.renaming !== it.id && g.open(it)}
    onkeydown={key}
    ondragstart={(e) => g.dragStart(e, it, g.parent)}
    ondragover={(e) => g.dragOver(e, it)}
    ondragleave={() => g.dragLeave(it)}
    ondrop={(e) => g.drop(e, it)}
  >
    <Icon name="folder" size={16} class="fico" />
    {#if g.renaming === it.id}
      <RenameInput name={it.name} onsubmit={(n) => g.rename(it, n)} />
    {:else}
      <span class="fname" dir="auto" title={it.name}>{it.name}</span>
    {/if}
    <span class="end">
      {#if it.favorite}<span class="fav" title={t("gallery.favorite")}><Icon name="star" size={13} filled stroke={2} /></span>{/if}
      {#if it.conventions}<span class="conv" title={t("gallery.hasConventions")}><Icon name="sliders" size={13} /><span class="sr-only">{t("gallery.hasConventions")}</span></span>{/if}
      <ShareSummary people={it.people} peopleNames={it.peopleNames} owner={it.owner} compact />
    </span>
    {#if archived}
      <button class="btn small" onclick={(e) => (e.stopPropagation(), g.restore(it))}>{t("gallery.restore")}</button>
    {:else if g.tab !== "offline"}
      <button
        bind:this={menuBtn}
        class="icon-btn more"
        aria-label={t("gallery.actionsFor", { name: it.name })}
        aria-haspopup="menu"
        aria-expanded="false"
        onclick={(e) => (e.stopPropagation(), menuBtn && g.menu(it, menuBtn))}><Icon name="more" /></button
      >
    {/if}
  </div>
{:else}
  <div
    class="tile"
    role="group"
    aria-label={it.name}
    class:sel={g.selected === it.id}
    data-item={it.id}
    data-kind="page"
    style:--i={index}
    draggable={canDrag && g.renaming !== it.id}
    ondragstart={(e) => g.dragStart(e, it, g.parent)}
  >
    <a
      class="frame"
      href={archived ? undefined : itemHref(it)}
      tabindex="0"
      aria-label={it.name}
      onclick={(e) => {
        e.preventDefault();
        if (!archived) g.open(it);
      }}
      onkeydown={key}
      draggable="false"
    >
      <Thumb id={it.id} name={it.name} thumb={it.thumb} version={it.version} {pending} />
    </a>
    <div class="hov">
      {#if archived}
        <button class="btn small glass" onclick={() => g.restore(it)}>{t("gallery.restore")}</button>
      {:else if g.tab === "offline"}
        <button class="btn small glass" onclick={() => g.removeOffline(it)}>{t("gallery.removeOffline")}</button>
      {:else}
        <button class="chip peek" aria-label={t("gallery.peek")} title={t("gallery.peekHint")} onclick={() => g.peek(it)}
          ><Icon name="eye" size={15} /></button
        >
        <button
          class="chip star"
          class:on={it.favorite}
          class:pop={starPop}
          aria-pressed={!!it.favorite}
          aria-label={it.favorite ? t("gallery.unstar", { name: it.name }) : t("gallery.star", { name: it.name })}
          onclick={star}><Icon name="star" size={15} filled={it.favorite} /></button
        >
        <button
          bind:this={menuBtn}
          class="chip"
          aria-label={t("gallery.actionsFor", { name: it.name })}
          aria-haspopup="menu"
          aria-expanded="false"
          onclick={() => menuBtn && g.menu(it, menuBtn)}><Icon name="more" size={15} /></button
        >
      {/if}
    </div>
    {#if g.renaming === it.id}
      <div class="t"><RenameInput name={it.name} onsubmit={(n) => g.rename(it, n)} /></div>
    {:else}
      <div class="t" dir="auto" title={it.name}>{it.name}</div>
    {/if}
    <div class="m">
      {#if it.favorite}<span class="fav" title={t("gallery.favorite")}><Icon name="star" size={13} filled stroke={2} /></span>{/if}
      {#if isNew(it)}<span class="nw" title={t("gallery.newVersion")}></span><span class="sr-only">{t("gallery.newVersion")}</span>{/if}
      <span class="mono meta" title={fmtDate(it.updatedAt, "long")}
        >{it.version ? `v${it.version} · ${fmtRelative(it.updatedAt)}` : fmtRelative(it.updatedAt)}</span
      >
      {#if archived && it.backendPurgeAt}
        <span class="purge" data-purge-notice>{t("gallery.purgeOn", { date: fmtDate(it.backendPurgeAt, "long") })}</span>
      {:else if g.tab !== "offline"}
        <span class="share"
          ><ShareSummary people={it.people} peopleNames={it.peopleNames} isPublic={it.public} linkViews={it.linkViews} owner={it.owner} /></span
        >
      {/if}
    </div>
  </div>
{/if}

<style>
  .tile,
  .folder {
    animation: tile-in 0.4s var(--ease) both;
    animation-delay: calc(min(var(--i), 12) * 22ms);
  }
  .tile {
    position: relative;
    min-inline-size: 0;
  }
  .frame {
    display: block;
    position: relative;
    aspect-ratio: 16 / 10;
    border-radius: 7px;
    border: 1px solid var(--line);
    overflow: hidden;
    background: var(--raise);
    transition:
      border-color var(--fast),
      transform 0.3s var(--ease),
      box-shadow 0.3s;
  }
  .tile:hover .frame {
    border-color: var(--line-2);
  }
  .frame:focus-visible,
  .tile.sel .frame {
    outline: none;
    border-color: var(--ac);
    box-shadow: 0 0 0 1px var(--ac);
  }
  .hov {
    position: absolute;
    inset-block-start: 7px;
    inset-inline-end: 7px;
    display: flex;
    gap: 4px;
    opacity: 0;
    transform: translateY(-2px);
    transition:
      opacity var(--fast),
      transform var(--fast);
  }
  .tile:hover .hov,
  .tile:focus-within .hov,
  .tile.sel .hov {
    opacity: 1;
    transform: none;
  }
  @media (hover: none) {
    .hov {
      opacity: 1;
      transform: none;
    }
    .hov .peek,
    .hov .star {
      display: none;
    }
  }
  .chip {
    inline-size: 28px;
    block-size: 28px;
    border-radius: 7px;
    display: grid;
    place-items: center;
    background: var(--glass);
    backdrop-filter: blur(4px);
    color: var(--tx);
    border: 1px solid color-mix(in srgb, var(--tx) 10%, transparent);
  }
  .chip:hover {
    background: var(--raise-2);
  }
  .chip.star.on {
    color: var(--ac);
  }
  .chip.pop :global(svg) {
    animation: pop 0.45s var(--spring);
  }
  .btn.glass {
    background: var(--glass);
    backdrop-filter: blur(4px);
  }
  .t {
    font-weight: 500;
    font-size: var(--fs-sm);
    margin-block: 9px 3px;
    line-height: 1.3;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .m {
    display: flex;
    align-items: center;
    gap: 7px;
    color: var(--mu);
    min-block-size: 18px;
    min-inline-size: 0;
  }
  .meta {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-inline-size: 0;
  }
  .share {
    margin-inline-start: auto;
    flex: none;
  }
  .fav {
    color: var(--ac);
    display: inline-flex;
    flex: none;
  }
  .conv {
    color: var(--mu-2);
    display: inline-flex;
  }
  .nw {
    inline-size: 6px;
    block-size: 6px;
    border-radius: 50%;
    background: var(--ac);
    flex: none;
  }
  .purge {
    font-size: var(--fs-xs);
    color: var(--bad);
  }

  .folder {
    position: relative;
    display: flex;
    align-items: center;
    gap: 9px;
    min-block-size: 44px;
    padding-block: 7px;
    padding-inline: 12px 6px;
    border: 1px solid var(--line);
    border-radius: 9px;
    cursor: pointer;
    min-inline-size: 0;
    transition:
      border-color var(--fast),
      background var(--fast),
      transform 0.2s var(--ease);
  }
  .folder:hover {
    border-color: var(--line-2);
    background: var(--raise);
  }
  .folder:focus-visible,
  .folder.sel {
    outline: none;
    border-color: var(--ac);
    box-shadow: 0 0 0 1px var(--ac);
  }
  .folder.drop {
    border-color: var(--ac);
    background: var(--ac-a);
    transform: scale(1.03);
  }
  .folder :global(.fico) {
    color: var(--mu-2);
  }
  .fname {
    min-inline-size: 0;
    line-height: 1.25;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .end {
    margin-inline-start: auto;
    display: flex;
    align-items: center;
    gap: 8px;
    flex: none;
    padding-inline: 6px;
    transition: opacity var(--fast);
  }
  .end:empty {
    display: none;
  }
  .folder .more {
    position: absolute;
    inset-inline-end: 6px;
    inset-block-start: 50%;
    margin-block-start: -15px;
    opacity: 0;
    background: var(--raise);
  }
  .folder:hover .more,
  .folder:focus-within .more,
  .folder.sel .more {
    opacity: 1;
  }
  .folder:hover .end,
  .folder:focus-within .end,
  .folder.sel .end {
    opacity: 0;
  }
  @media (hover: none) {
    .folder .more {
      position: static;
      margin: 0;
      opacity: 1;
      background: none;
    }
    .folder .end {
      opacity: 1 !important;
    }
  }
  @media (max-width: 860px) {
    .folder {
      min-block-size: 52px;
      padding-inline-start: 10px;
    }
    .folder .end {
      display: none;
    }
  }
  @keyframes tile-in {
    from {
      opacity: 0;
      transform: translateY(6px);
    }
  }
  @keyframes pop {
    35% {
      transform: scale(0.5) rotate(-15deg);
    }
    70% {
      transform: scale(1.25);
    }
  }
</style>
