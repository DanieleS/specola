<script lang="ts">
  import { api, type SearchResult, type StyleRef } from "./api";
  import { t } from "./i18n.svelte";
  import Icon from "./ui/Icon.svelte";
  import Thumb from "./ui/Thumb.svelte";

  let {
    value,
    storedId = null,
    disabled = false,
    onchange,
  }: {
    /** The chosen page, or null. */
    value: StyleRef | null;
    /** The stored reference, when value is null because the page can't be seen any more. */
    storedId?: string | null;
    disabled?: boolean;
    onchange: (ref: StyleRef | null) => void;
  } = $props();

  let picking = $state(false);
  let query = $state("");
  let results = $state<SearchResult[] | null>(null);
  let error = $state("");
  let seq = 0;

  // Debounced; a stale response never overwrites a newer one.
  $effect(() => {
    const q = query.trim();
    if (!picking || !q) {
      results = null;
      return;
    }
    const n = ++seq;
    const timer = setTimeout(() => {
      api
        .search(q)
        .then((r) => n === seq && ((results = r), (error = "")))
        .catch((e) => n === seq && (error = e instanceof Error ? e.message : String(e)));
    }, 250);
    return () => clearTimeout(timer);
  });

  function choose(r: SearchResult) {
    onchange({ id: r.id, name: r.name, version: r.version ?? 1, folderId: null });
    picking = false;
    query = "";
  }

</script>

{#if picking}
  <div class="pick">
    <div class="bar">
      <!-- svelte-ignore a11y_autofocus -->
      <input
        type="search"
        class="input grow"
        bind:value={query}
        autofocus
        placeholder={t("styleRef.search")}
        aria-label={t("styleRef.searchLabel")}
      />
      <button type="button" class="btn" onclick={() => ((picking = false), (query = ""))}>{t("common.cancel")}</button>
    </div>
    <div class="res">
      {#if error}
        <p class="error">{error}</p>
      {:else if !query.trim()}
        <p class="dim">{t("styleRef.type")}</p>
      {:else if results === null}
        <p class="dim">{t("styleRef.searching")}</p>
      {:else if results.length === 0}
        <p class="dim">{t("styleRef.none")}</p>
      {:else}
        {#each results as r (r.id)}
          <button type="button" class="row" onclick={() => choose(r)}>
            <span class="mini"><Thumb id={r.id} name={r.name} thumb={r.thumb} small /></span>
            <span class="truncate grow" dir="auto">{r.name}</span>
            <span class="mono dim">v{r.version}</span>
          </button>
        {/each}
      {/if}
    </div>
  </div>
{:else if value}
  <div class="chosen">
    <a href={`/page/${value.id}`} class="pg">
      <span class="ic"><Icon name="page" size={16} /></span>
      <span class="txt">
        <span class="truncate name" dir="auto">{value.name}</span>
        <small class="dim truncate">{t("styleRef.current", { v: value.version })}</small>
      </span>
    </a>
    <div class="acts">
      <button type="button" class="btn" {disabled} onclick={() => (picking = true)}>{t("styleRef.change")}</button>
      <button type="button" class="btn" {disabled} onclick={() => onchange(null)}>{t("common.remove")}</button>
    </div>
  </div>
{:else}
  <div class="acts">
    {#if storedId}
      <span class="muted">{t("styleRef.gone")}</span>
      <button type="button" class="btn" {disabled} onclick={() => onchange(null)}>{t("common.remove")}</button>
    {/if}
    <button type="button" class="btn" {disabled} onclick={() => (picking = true)}>{t("styleRef.choose")}</button>
  </div>
{/if}

<style>
  .pick {
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
    overflow: hidden;
  }
  .bar {
    display: flex;
    gap: 8px;
    padding: 8px;
    border-block-end: 1px solid var(--line);
  }
  .grow {
    flex: 1;
    min-inline-size: 0;
  }
  .res {
    max-block-size: 224px;
    overflow-y: auto;
  }
  .res p {
    padding: 12px;
    font-size: var(--fs-sm);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    inline-size: 100%;
    padding-block: 8px;
    padding-inline: 12px;
    font-size: var(--fs-sm);
  }
  .row:hover {
    background: var(--raise);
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
  .chosen {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding: 12px;
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
  }
  .pg {
    flex: 1 1 12rem;
    min-inline-size: 0;
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .ic {
    inline-size: 36px;
    block-size: 36px;
    border-radius: var(--radius);
    background: var(--raise-2);
    display: grid;
    place-items: center;
    flex: none;
  }
  .txt {
    display: grid;
    min-inline-size: 0;
  }
  .name {
    font-weight: 500;
  }
  .txt small {
    font-size: var(--fs-xs);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .acts .muted {
    font-size: var(--fs-sm);
  }
</style>
