<script lang="ts">
  // A page at a glance, beside the gallery: its picture (or the page itself
  // when it has none yet), who sees it, and Open. Arrows step to the next
  // page, Escape closes.
  import { onMount } from "svelte";
  import { api, type PageMeta, type TreeItem } from "../api";
  import { fmtDateTime, fmtList, t } from "../i18n.svelte";
  import { itemHref } from "../library.svelte";
  import * as offline from "../offline.svelte";
  import PageFrame from "../PageFrame.svelte";
  import Icon from "../ui/Icon.svelte";
  import ShareSummary from "../ui/ShareSummary.svelte";
  import Thumb, { thumbUrl } from "../ui/Thumb.svelte";

  let { it, onclose, onstep }: { it: TreeItem; onclose: () => void; onstep: (d: number) => void } = $props();

  let meta = $state<PageMeta | null>(null);
  let box = $state<HTMLDivElement>();
  // Without a picture, the page itself, once its meta is in.
  $effect(() => {
    const id = it.id;
    meta = null;
    if (it.thumb || !offline.net.online) return;
    api.pageMeta(id).then((m) => id === it.id && (meta = m)).catch(() => {});
  });

  onMount(() => {
    const before = document.activeElement as HTMLElement | null;
    box?.focus();
    return () => before?.focus?.();
  });

  function key(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.stopPropagation();
      onclose();
    } else if (e.key === "ArrowDown" || e.key === "ArrowRight") {
      e.preventDefault();
      e.stopPropagation();
      onstep(1);
    } else if (e.key === "ArrowUp" || e.key === "ArrowLeft") {
      e.preventDefault();
      e.stopPropagation();
      onstep(-1);
    } else if (e.key === " ") {
      e.preventDefault();
      onclose();
    }
  }
</script>

<div class="scrim" role="presentation" onclick={onclose}></div>
<div bind:this={box} class="peek" role="dialog" aria-label={t("peek.label", { name: it.name })} tabindex="-1" onkeydown={key}>
  <header>
    <span class="mini"><Thumb id={it.id} name={it.name} thumb={it.thumb} small /></span>
    <b class="truncate" dir="auto">{it.name}</b>
    {#if it.version}<span class="mono dim">v{it.version}</span>{/if}
    <a class="btn primary" href={itemHref(it)} onclick={onclose}>{t("common.open")}</a>
    <button class="icon-btn" aria-label={t("common.close")} onclick={onclose}><Icon name="close" /></button>
  </header>
  <div class="pv">
    {#key it.id}
      {#if it.thumb}
        <img src={thumbUrl(it.id, it.thumb)} alt="" />
      {:else if meta}
        <div class="live"><PageFrame id={it.id} {meta} version={meta.version} readOffline={false} /></div>
      {:else}
        <div class="ph"><Thumb id={it.id} name={it.name} version={it.version} /></div>
      {/if}
    {/key}
  </div>
  <footer>
    {#if it.owner}
      <span>{t("share.from", { name: it.owner })}</span>
    {:else if it.people || it.public}
      <span class="who"
        ><ShareSummary people={it.people} peopleNames={it.peopleNames} isPublic={it.public} linkViews={it.linkViews} />
        {#if it.peopleNames?.length}<span class="truncate">{fmtList(it.peopleNames)}</span>{/if}</span
      >
    {:else}
      <span>{t("peek.onlyYou")}</span>
    {/if}
    <span class="mono">{fmtDateTime(it.updatedAt)}</span>
    <span class="keys"><kbd>↑</kbd> <kbd>↓</kbd> {t("peek.others")} · <kbd>Esc</kbd></span>
  </footer>
</div>

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 70;
    background: var(--scrim);
    animation: fade 0.2s;
  }
  .peek {
    position: fixed;
    z-index: 71;
    inset-block: 12px;
    inset-inline-end: 12px;
    inline-size: min(640px, calc(100% - 24px));
    display: flex;
    flex-direction: column;
    background: var(--raise);
    border: 1px solid var(--line-2);
    border-radius: var(--radius-lg);
    overflow: hidden;
    box-shadow: var(--shadow);
    animation: in 0.32s var(--ease);
  }
  .peek:focus {
    outline: none;
  }
  header {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-block: 10px;
    padding-inline: 14px 10px;
    border-block-end: 1px solid var(--line-2);
  }
  header b {
    flex: 1;
    font-weight: 600;
  }
  .mini {
    position: relative;
    inline-size: 28px;
    block-size: 18px;
    border-radius: 3px;
    overflow: hidden;
    border: 1px solid var(--line-2);
    flex: none;
  }
  .pv {
    flex: 1;
    position: relative;
    overflow: hidden;
    background: var(--bg);
  }
  .pv img {
    inline-size: 100%;
    block-size: 100%;
    object-fit: contain;
    object-position: top center;
    animation: fade 0.3s;
  }
  .live,
  .ph {
    position: absolute;
    inset: 0;
    display: flex;
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 14px;
    padding-block: 10px;
    padding-inline: 14px;
    border-block-start: 1px solid var(--line-2);
    color: var(--mu);
    font-size: var(--fs-xs);
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-inline-size: 0;
  }
  .keys {
    margin-inline-start: auto;
  }
  @keyframes in {
    from {
      opacity: 0;
      translate: 30px 0;
    }
  }
  :global([dir="rtl"]) .peek {
    animation-name: in-rtl;
  }
  @keyframes in-rtl {
    from {
      opacity: 0;
      translate: -30px 0;
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @media (max-width: 860px) {
    .keys {
      display: none;
    }
  }
</style>
