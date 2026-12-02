<script lang="ts">
  import { untrack } from "svelte";
  import { api, type Role, type TreeItem } from "./api";
  import { t } from "./i18n.svelte";
  import { moveItem } from "./library.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Icon from "./ui/Icon.svelte";

  export type Crumb = { id: string | null; name: string; role: Role };

  let {
    item,
    start,
    onclose,
  }: {
    item: TreeItem;
    /** Where browsing starts: the gallery's current breadcrumbs. */
    start: Crumb[];
    onclose: (moved: boolean) => void;
  } = $props();

  // Browsing starts where the gallery is; later changes to it don't matter.
  let stack = $state<Crumb[]>(untrack(() => [...start]));
  let folders = $state<TreeItem[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state("");

  let here = $derived(stack[stack.length - 1]);
  // The top of a "Shared with me" trail isn't a folder either.
  let isSharedTop = $derived(here.id === null && here.role !== "owner");
  // Moving to your Home puts the item in its creator's home, so owners only.
  let canDrop = $derived(
    !isSharedTop &&
      (here.id === null ? item.role === "owner" : here.role !== "viewer") &&
      here.id !== item.id,
  );

  $effect(() => {
    const crumb = stack[stack.length - 1];
    loading = true;
    const load = crumb.id === null && crumb.role !== "owner" ? api.shared() : api.tree(crumb.id);
    load
      .then((d) => (folders = d.filter((f) => f.kind === "folder" && f.id !== item.id)))
      .catch((e) => (error = String(e)))
      .finally(() => (loading = false));
  });

  // Where the item is now: the folder the gallery shows.
  const from = untrack(() => start[start.length - 1]?.id ?? null);

  async function moveHere() {
    busy = true;
    error = "";
    try {
      // Moves it, says so, and offers Undo.
      await moveItem(item, { id: here.id, name: here.id === null ? t("nav.mine") : here.name }, from);
      onclose(false);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
</script>

<Dialog title={t("move.title", { name: item.name })} onclose={() => onclose(false)} locked={busy}>
  <nav class="crumbs" aria-label={t("gallery.path")}>
    {#each stack as c, i (i)}
      {#if i > 0}<Icon name="chevron-right" size={12} class="sep" />{/if}
      <button class:cur={i === stack.length - 1} onclick={() => (stack = stack.slice(0, i + 1))}
        >{i === 0 ? (c.role === "owner" ? t("nav.mine") : t("nav.shared")) : c.name}</button
      >
    {/each}
  </nav>

  <div class="box">
    {#if loading}
      <p class="dim">{t("common.loading")}</p>
    {:else if folders.length === 0}
      <p class="dim">{t("move.noSub")}</p>
    {:else}
      {#each folders as f (f.id)}
        <button class="row" onclick={() => (stack = [...stack, { id: f.id, name: f.name, role: f.role }])}>
          <Icon name="folder" size={15} />
          <span class="truncate grow" dir="auto">{f.name}</span>
          {#if f.role === "viewer"}<span class="badge">{t("move.viewOnly")}</span>{/if}
          <Icon name="chevron-right" size={12} />
        </button>
      {/each}
    {/if}
  </div>

  {#if error}<p class="error">{error}</p>{/if}

  {#snippet footer()}
    <p class="why dim">
      {#if isSharedTop}{t("move.openFirst")}
      {:else if here.id === null && item.role !== "owner"}{t("move.ownerOnly")}
      {:else if here.id !== null && here.role === "viewer"}{t("move.viewerFolder")}
      {/if}
    </p>
    <button class="btn" onclick={() => onclose(false)}>{t("common.cancel")}</button>
    <button disabled={!canDrop || busy} onclick={moveHere} class="btn primary">{t("move.here")}</button>
  {/snippet}
</Dialog>

<style>
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px;
    font-size: var(--fs-sm);
  }
  .crumbs button {
    padding-block: 2px;
    padding-inline: 6px;
    border-radius: 5px;
    color: var(--mu);
  }
  .crumbs button:hover,
  .crumbs button.cur {
    color: var(--tx);
  }
  .crumbs :global(.sep) {
    color: var(--mu-2);
  }
  .box {
    block-size: 240px;
    overflow-y: auto;
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
  }
  .box p {
    padding: 12px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    inline-size: 100%;
    min-block-size: 38px;
    padding-inline: 12px;
    color: var(--tx);
  }
  .row:hover {
    background: var(--raise-2);
  }
  .row :global(.icon) {
    color: var(--mu-2);
  }
  .grow {
    flex: 1;
    min-inline-size: 0;
  }
  .why {
    flex: 1;
    font-size: var(--fs-xs);
  }
</style>
