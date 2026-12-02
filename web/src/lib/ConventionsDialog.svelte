<script lang="ts">
  import { api, MAX_PREFERENCE_CHARS, type Conventions, type StyleRef } from "./api";
  import { fmtDate, t } from "./i18n.svelte";
  import StyleRefPicker from "./StyleRefPicker.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Icon from "./ui/Icon.svelte";

  let {
    id,
    name,
    onclose,
  }: {
    /** The folder, which the caller owns. */
    id: string;
    name: string;
    onclose: (changed: boolean) => void;
  } = $props();

  let loading = $state(true);
  let own = $state<Conventions | null>(null);
  let inherited = $state<Conventions | null>(null);
  let text = $state("");
  let styleRef = $state<StyleRef | null>(null);
  let storedId = $state<string | null>(null);
  let busy = $state(false);
  let error = $state("");

  // Folders the user can't open are "…" in the path (the source included).
  let inheritedFrom = $derived(
    inherited && inherited.folderName !== "…" ? inherited.path : t("conv.hiddenFolder"),
  );
  let count = $derived([...text].length);
  let tooLong = $derived(count > MAX_PREFERENCE_CHARS);

  // The dialog is made for one folder: it loads once.
  function load() {
    return api.folderConventions(id);
  }
  load()
    .then((c) => {
      own = c.own;
      inherited = c.effective && c.effective.folderId !== id ? c.effective : null;
      text = c.own?.text ?? "";
      styleRef = c.own?.styleRef ?? null;
      storedId = c.own?.styleRefId ?? null;
    })
    .catch((e) => (error = e instanceof Error ? e.message : String(e)))
    .finally(() => (loading = false));

  async function run(fn: () => Promise<unknown>) {
    busy = true;
    error = "";
    try {
      await fn();
      onclose(true);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function save(e: Event) {
    e.preventDefault();
    run(() => api.setFolderConventions(id, text, styleRef?.id ?? storedId));
  }

  const fmt = (s: string) => fmtDate(s);
</script>

<Dialog title={t("conv.title", { name })} onclose={() => onclose(false)} locked={busy} wide>
  <p class="muted">{t("conv.intro")}</p>

  {#if loading}
    <p class="dim">{t("common.loading")}</p>
  {:else}
    <form id="conv-form" onsubmit={save} class="form">
      {#if inherited && !own}
        <div class="box">
          <p class="muted">{t("conv.inherited", { from: inheritedFrom, by: inherited.updatedBy })}</p>
          {#if inherited.text}<pre>{inherited.text}</pre>{/if}
        </div>
      {/if}

      <label class="field">
        <span>{t("conv.label")} <span class="dim">(Markdown)</span></span>
        <textarea class="textarea mono-text" bind:value={text} rows="8" placeholder={t("conv.placeholder")}></textarea>
      </label>
      <div class="count">
        <span>{own ? t("conv.lastChanged", { by: own.updatedBy, date: fmt(own.updatedAt) }) : ""}</span>
        <span class:error={tooLong}>{count} / {MAX_PREFERENCE_CHARS}</span>
      </div>

      <div class="field">
        <span>{t("conv.styleRef")}</span>
        <StyleRefPicker
          value={styleRef}
          {storedId}
          disabled={busy}
          onchange={(r) => {
            styleRef = r;
            storedId = r?.id ?? null;
          }}
        />
        <small class="dim">{t("conv.styleRefHint")}</small>
      </div>

      <div class="note">
        <Icon name="alert" size={15} />
        <span>{t("conv.note")}</span>
      </div>

      {#if error}<p class="error">{error}</p>{/if}
    </form>
  {/if}

  {#snippet footer()}
    {#if own}
      <button type="button" class="btn quiet del" disabled={busy} onclick={() => run(() => api.deleteFolderConventions(id))}
        >{t("conv.remove")}</button
      >
    {/if}
    <span class="sp"></span>
    <button type="button" class="btn" onclick={() => onclose(false)}>{t("common.cancel")}</button>
    <button type="submit" form="conv-form" class="btn primary" disabled={busy || tooLong || loading}>{t("common.save")}</button>
  {/snippet}
</Dialog>

<style>
  .form {
    display: grid;
    gap: 12px;
  }
  .box {
    padding: 12px;
    border-radius: var(--radius);
    border: 1px solid var(--line-2);
    background: var(--raise-2);
    display: grid;
    gap: 6px;
  }
  pre {
    white-space: pre-wrap;
    font-size: var(--fs-xs);
    color: var(--mu);
    max-block-size: 96px;
    overflow-y: auto;
    margin: 0;
  }
  .mono-text {
    font-family: var(--font-mono);
    font-size: 13px;
    inline-size: 100%;
  }
  .count {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    font-size: var(--fs-xs);
    color: var(--mu-2);
    margin-block-start: -6px;
  }
  .note {
    display: flex;
    gap: 10px;
    padding: 12px;
    border-radius: var(--radius);
    background: var(--warn-a);
    color: var(--tx);
    font-size: var(--fs-xs);
    line-height: 1.5;
  }
  .note :global(.icon) {
    color: var(--warn);
    flex: none;
  }
  .sp {
    flex: 1;
  }
  .del:hover:not(:disabled) {
    color: var(--bad);
  }
</style>
