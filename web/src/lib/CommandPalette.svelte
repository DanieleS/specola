<script lang="ts">
  // ⌘K (or /): find a page by its name or its text, or run a command. The
  // search is the server's full-text one; with nothing typed, the pages
  // opened lately.
  import { onMount } from "svelte";
  import { api, type SearchResult } from "./api";
  import { fmtRelative, t } from "./i18n.svelte";
  import { itemHref, setLayout } from "./library.svelte";
  import * as offline from "./offline.svelte";
  import { navigate } from "./router.svelte";
  import { setTheme, theme } from "./theme.svelte";
  import Icon, { type IconName } from "./ui/Icon.svelte";
  import Thumb from "./ui/Thumb.svelte";

  let { onclose }: { onclose: () => void } = $props();

  type Row =
    | { type: "page"; id: string; name: string; thumb?: string; detail: string; snippet?: string; href: string }
    | { type: "action"; id: string; name: string; icon: IconName; run: () => void };

  let q = $state("");
  let results = $state<SearchResult[] | null>(null);
  let searching = $state(false);
  let failed = $state("");
  let active = $state(0);
  let input = $state<HTMLInputElement>();
  let list = $state<HTMLDivElement>();
  let seq = 0;

  onMount(() => {
    const before = document.activeElement as HTMLElement | null;
    input?.focus();
    return () => before?.focus?.();
  });

  // Debounced; a stale answer never overwrites a newer one.
  $effect(() => {
    const term = q.trim();
    failed = "";
    if (!term || !offline.net.online) {
      results = null;
      searching = false;
      return;
    }
    const n = ++seq;
    searching = true;
    const timer = setTimeout(() => {
      api
        .search(term)
        .then((r) => n === seq && (results = r))
        .catch((e) => n === seq && (failed = String(e)))
        .finally(() => n === seq && (searching = false));
    }, 180);
    return () => clearTimeout(timer);
  });

  const go = (href: string) => () => {
    onclose();
    navigate(href);
  };

  let actions = $derived<Row[]>([
    { type: "action", id: "new", name: t("palette.newPage"), icon: "plus", run: go("/new") },
    { type: "action", id: "mine", name: t("palette.goTo", { place: t("nav.mine") }), icon: "home", run: go("/") },
    { type: "action", id: "shared", name: t("palette.goTo", { place: t("nav.shared") }), icon: "people", run: go("/shared") },
    { type: "action", id: "favorites", name: t("palette.goTo", { place: t("nav.favorites") }), icon: "star", run: go("/favorites") },
    { type: "action", id: "offline", name: t("palette.goTo", { place: t("nav.offline") }), icon: "device", run: go("/offline") },
    { type: "action", id: "archived", name: t("palette.goTo", { place: t("nav.archived") }), icon: "archive", run: go("/archived") },
    { type: "action", id: "settings", name: t("palette.goTo", { place: t("nav.settings") }), icon: "sliders", run: go("/settings") },
    { type: "action", id: "connect", name: t("nav.connect"), icon: "plug", run: go("/connect") },
    { type: "action", id: "grid", name: t("palette.grid"), icon: "grid", run: () => (setLayout("grid"), onclose()) },
    { type: "action", id: "list", name: t("palette.list"), icon: "list", run: () => (setLayout("list"), onclose()) },
    {
      type: "action",
      id: "theme",
      name: theme.choice === "light" || (theme.choice === "system" && matchMedia("(prefers-color-scheme: light)").matches) ? t("palette.dark") : t("palette.light"),
      icon: "moon",
      run: () => {
        const light = theme.choice === "light" || (theme.choice === "system" && matchMedia("(prefers-color-scheme: light)").matches);
        setTheme(light ? "dark" : "light");
        onclose();
      },
    },
  ]);

  let recent = $derived<Row[]>(
    Object.values(offline.index.pages)
      .sort((a, b) => b.usedAt.localeCompare(a.usedAt))
      .slice(0, 6)
      .map((p) => ({ type: "page", id: p.id, name: p.name, detail: fmtRelative(p.usedAt), href: itemHref({ kind: "page", id: p.id }) })),
  );

  let pages = $derived<Row[]>(
    (results ?? []).map((r) => ({
      type: "page",
      id: r.id,
      name: r.name,
      thumb: r.thumb,
      detail: r.owner ? t("share.from", { name: r.owner }) : `v${r.version}`,
      snippet: r.snippet,
      href: itemHref(r),
    })),
  );

  let term = $derived(q.trim().toLocaleLowerCase());
  let matchedActions = $derived(term ? actions.filter((a) => a.name.toLocaleLowerCase().includes(term)) : actions.slice(0, 5));
  let pageRows = $derived(term ? pages : recent);
  let rows = $derived([...pageRows, ...matchedActions]);

  $effect(() => {
    void rows.length;
    active = 0;
  });

  function pick(r: Row) {
    if (r.type === "action") r.run();
    else go(r.href)();
  }

  function key(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onclose();
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      active = (active + (e.key === "ArrowDown" ? 1 : -1) + rows.length) % Math.max(rows.length, 1);
      list?.querySelector(`[data-i="${active}"]`)?.scrollIntoView({ block: "nearest" });
    } else if (e.key === "Enter" && rows[active]) {
      e.preventDefault();
      pick(rows[active]);
    }
  }
</script>

<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="pal" role="dialog" aria-modal="true" aria-label={t("palette.label")}>
  <div class="in">
    <Icon name="search" size={16} />
    <input
      bind:this={input}
      bind:value={q}
      placeholder={t("palette.placeholder")}
      aria-label={t("palette.placeholder")}
      role="combobox"
      aria-expanded="true"
      aria-controls="palette-list"
      aria-activedescendant={rows[active] ? `pal-${active}` : undefined}
      autocomplete="off"
      spellcheck="false"
      onkeydown={key}
    />
    {#if searching}<span class="spin"></span>{/if}
  </div>
  <div bind:this={list} class="res" id="palette-list" role="listbox">
    {#if pageRows.length}
      <div class="mh">{term ? t("palette.pages") : t("palette.recent")}</div>
    {/if}
    {#each rows as r, i (r.type + r.id)}
      {#if i === pageRows.length && matchedActions.length}<div class="mh">{t("palette.actions")}</div>{/if}
      <button
        class="row"
        class:act={i === active}
        id="pal-{i}"
        data-i={i}
        role="option"
        aria-selected={i === active}
        onmousemove={() => (active = i)}
        onclick={() => pick(r)}
      >
        {#if r.type === "page"}
          <span class="mini"><Thumb id={r.id} name={r.name} thumb={r.thumb} small /></span>
          <span class="txt">
            <span class="truncate" dir="auto">{r.name}</span>
            {#if r.snippet}
              <!-- Safe: the server escapes the text and only adds <mark> tags. -->
              <span class="snip">{@html r.snippet}</span>
            {/if}
          </span>
          <small class="mono">{r.detail}</small>
        {:else}
          <span class="ico"><Icon name={r.icon} size={15} /></span>
          <span class="txt">{r.name}</span>
        {/if}
      </button>
    {/each}
    {#if term && !searching && results && !results.length && !matchedActions.length}
      <p class="none">{t("palette.none", { q: q.trim() })}</p>
    {/if}
    {#if failed}<p class="none error">{failed}</p>{/if}
    {#if term && !offline.net.online}<p class="none">{t("palette.offline")}</p>{/if}
  </div>
  <div class="foot">
    <span><kbd>↑</kbd> <kbd>↓</kbd> {t("palette.choose")}</span>
    <span><kbd>↵</kbd> {t("common.open")}</span>
    <span><kbd>Esc</kbd> {t("common.close")}</span>
  </div>
</div>

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 80;
    background: var(--scrim);
    animation: fade 0.18s;
  }
  .pal {
    position: fixed;
    z-index: 81;
    inset-block-start: 13vh;
    inset-inline: 0;
    margin-inline: auto;
    inline-size: min(620px, calc(100% - 24px));
    background: var(--raise);
    border: 1px solid var(--line-2);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    overflow: hidden;
    animation: in 0.22s var(--spring);
  }
  .in {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-inline: 16px;
    border-block-end: 1px solid var(--line-2);
    color: var(--mu);
  }
  input {
    flex: 1;
    block-size: 52px;
    border: 0;
    background: none;
    font-size: var(--fs-lg);
    outline: none;
    color: var(--tx);
  }
  .res {
    max-block-size: min(420px, 60vh);
    overflow-y: auto;
    padding: 6px;
  }
  .mh {
    padding-block: 8px 3px;
    padding-inline: 9px;
    font-size: var(--fs-xs);
    color: var(--mu-2);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    inline-size: 100%;
    padding-block: 7px;
    padding-inline: 9px;
    border-radius: 8px;
    font-size: var(--fs-sm);
  }
  .row.act {
    background: color-mix(in srgb, var(--tx) 8%, transparent);
  }
  .mini {
    position: relative;
    inline-size: 32px;
    block-size: 20px;
    border-radius: 3px;
    overflow: hidden;
    border: 1px solid var(--line-2);
    flex: none;
  }
  .ico {
    inline-size: 32px;
    display: grid;
    place-items: center;
    color: var(--mu);
    flex: none;
  }
  .txt {
    flex: 1;
    min-inline-size: 0;
    display: grid;
  }
  .snip {
    color: var(--mu);
    font-size: var(--fs-xs);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .snip :global(mark) {
    background: var(--ac-a);
    color: var(--tx);
    border-radius: 2px;
  }
  small {
    color: var(--mu-2);
    flex: none;
  }
  .none {
    padding: 14px;
    color: var(--mu);
    font-size: var(--fs-sm);
  }
  .foot {
    display: flex;
    gap: 14px;
    padding-block: 8px;
    padding-inline: 14px;
    border-block-start: 1px solid var(--line-2);
    color: var(--mu-2);
    font-size: var(--fs-xs);
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translateY(-6px) scale(0.98);
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @media (max-width: 860px) {
    .pal {
      inset-block-start: 10px;
    }
    .foot {
      display: none;
    }
  }
</style>
