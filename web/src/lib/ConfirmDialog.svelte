<script lang="ts">
  import type { Snippet } from "svelte";
  import { backendErrorMessage } from "./errors";
  import { t } from "./i18n.svelte";
  import Dialog from "./ui/Dialog.svelte";

  // Asks before doing something that can't be taken back lightly, then does
  // it, saying what went wrong in place so the reader can retry or cancel.
  // For the worst of them, the reader types a word (the page's title) first:
  // a click alone is too easy to make by mistake.
  let {
    title,
    confirmLabel,
    danger = false,
    typeToConfirm = "",
    progress = null,
    run,
    onclose,
    children,
  }: {
    title: string;
    confirmLabel: string;
    /** Red: it destroys something. */
    danger?: boolean;
    /** Text the reader must type before confirming. */
    typeToConfirm?: string;
    /** 0–1 while run reports how far it got (an upload); null otherwise. */
    progress?: number | null;
    run: () => Promise<void>;
    /** done: run finished without an error. */
    onclose: (done: boolean) => void;
    children: Snippet;
  } = $props();

  let typed = $state("");
  let busy = $state(false);
  let error = $state("");
  let ready = $derived(!typeToConfirm || typed.trim() === typeToConfirm.trim());

  async function confirm(e: SubmitEvent) {
    e.preventDefault();
    if (!ready || busy) return;
    busy = true;
    error = "";
    try {
      await run();
      onclose(true);
    } catch (err) {
      error = backendErrorMessage(err);
    } finally {
      busy = false;
    }
  }

  // Not while it runs: closing would hide how it ended.
  const close = () => !busy && onclose(false);
</script>

<Dialog {title} onclose={close} locked={busy} role="alertdialog" attrs={{ "data-confirm-dialog": true }}>
  <form id="confirm-form" class="form" onsubmit={confirm}>
    <div class="msg">{@render children()}</div>

    {#if typeToConfirm}
      <label class="field">
        <span>{t("confirm.type")} <strong dir="auto">{typeToConfirm}</strong></span>
        <input class="input" bind:value={typed} autocomplete="off" spellcheck="false" disabled={busy} />
      </label>
    {/if}

    {#if busy && progress !== null}
      <div role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(progress * 100)}>
        <div class="track"><div class="fill" style:inline-size="{Math.round(progress * 100)}%"></div></div>
        <p class="dim small">
          {progress < 1 ? t("confirm.uploading", { pct: Math.round(progress * 100) }) : t("confirm.importing")}
        </p>
      </div>
    {/if}

    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </form>

  {#snippet footer()}
    <button type="button" class="btn" disabled={busy} onclick={close}>{t("common.cancel")}</button>
    <button type="submit" form="confirm-form" disabled={!ready || busy} class="btn {danger ? 'danger' : 'primary'}"
      >{busy ? t("common.working") : confirmLabel}</button
    >
  {/snippet}
</Dialog>

<style>
  .form {
    display: grid;
    gap: 12px;
  }
  .msg {
    display: grid;
    gap: 8px;
    color: var(--tx);
  }
  .track {
    block-size: 6px;
    border-radius: 3px;
    background: var(--line-2);
    overflow: hidden;
  }
  .fill {
    block-size: 100%;
    background: var(--ac);
    transition: inline-size 0.2s;
  }
  .small {
    font-size: var(--fs-xs);
    margin-block-start: 4px;
  }
</style>
