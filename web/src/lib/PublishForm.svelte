<script lang="ts">
  import { api, type BundleUpload } from "./api";
  import { navigate } from "./router.svelte";
  import { backends } from "./backends.svelte";
  import { t } from "./i18n.svelte";
  import Icon from "./ui/Icon.svelte";
  import PageBar from "./ui/PageBar.svelte";
  import { toast } from "./ui/toast.svelte";

  let { folderId = null }: { folderId?: string | null } = $props();

  let name = $state("");
  let html = $state("");
  let note = $state("");
  let busy = $state(false);
  let error = $state("");

  // An app with a build step is published as a bundle from its project,
  // with the Vite plugin: this gets the commands to run there.
  // The link is made for the title, folder and note given when it was asked
  // for: once they change, its commands are no longer shown.
  let upload = $state<(BundleUpload & { for: string }) | null>(null);
  let uploadFor = $derived(JSON.stringify([name.trim(), folderId, note]));
  let shownUpload = $derived(upload?.for === uploadFor ? upload : null);
  let uploading = $state(false);

  async function bundleUpload() {
    error = "";
    if (!name.trim()) {
      error = t("publish.titleFirst");
      return;
    }
    uploading = true;
    try {
      const what = uploadFor;
      upload = { ...(await api.bundleUpload({ kind: "new", title: name.trim(), folderId, note })), for: what };
    } catch (err) {
      error = String(err);
    } finally {
      uploading = false;
    }
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast(t("publish.copied"), { icon: "copy" });
    } catch {
      prompt(t("publish.copyThis"), text);
    }
  }

  async function submit(e: Event) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      const r = await api.createPage(name.trim(), html, folderId, note);
      navigate(`/page/${r.id}`);
    } catch (err) {
      error = String(err);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet command(text: string)}
  <div class="cmd">
    <code data-command>{text}</code>
    <button type="button" class="icon-btn" aria-label={t("common.copy")} title={t("common.copy")} onclick={() => copy(text)}
      ><Icon name="copy" size={15} /></button
    >
  </div>
{/snippet}

<PageBar title={t("publish.title")} />

<div class="wrap">
  <p class="muted">{folderId ? t("publish.intoFolder") : t("publish.intoHome")}</p>
  <form onsubmit={submit} class="form">
    <label class="field">
      <span>{t("publish.name")}</span>
      <input class="input" bind:value={name} required placeholder={t("publish.namePlaceholder")} />
    </label>
    <div class="box">
      <p>
        {t("publish.bundleIntro")}
        <button type="button" disabled={uploading} onclick={bundleUpload} class="link"
          >{uploading ? t("publish.gettingLink") : t("publish.getCommands")}</button
        >
      </p>
      {#if backends.known && !backends.enabled}
        <p data-backends-off>{t("publish.backendsOff")}</p>
      {:else if backends.known && !backends.available}
        <p data-backends-off>{t("publish.runnerDown")}</p>
      {/if}
      {#if shownUpload}
        <p>{t("publish.inProject")}</p>
        {@render command(shownUpload.pluginInstall)}
        <p>{t("publish.thenAdd")}</p>
        {@render command(shownUpload.command)}
      {/if}
    </div>
    <label class="field">
      <span>HTML</span>
      <textarea class="textarea code" bind:value={html} required rows="16" placeholder="<!doctype html>…"></textarea>
    </label>
    <label class="field">
      <span>{t("publish.note")} <span class="dim">{t("publish.optional")}</span></span>
      <input class="input" bind:value={note} maxlength="500" placeholder={t("publish.notePlaceholder")} />
    </label>
    {#if error}<p class="error">{error}</p>{/if}
    <div class="acts">
      <button type="submit" disabled={busy} class="btn primary">{busy ? t("publish.publishing") : t("publish.publish")}</button>
      <button type="button" onclick={() => history.back()} class="btn">{t("common.cancel")}</button>
    </div>
  </form>
</div>

<style>
  .wrap {
    inline-size: 100%;
    max-inline-size: 760px;
    margin-inline: auto;
    padding-block: 20px 80px;
    padding-inline: 24px;
    display: grid;
    gap: 16px;
    align-content: start;
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .box {
    display: grid;
    gap: 8px;
    padding: 14px;
    border-radius: var(--radius);
    border: 1px solid var(--line);
    background: var(--raise);
    color: var(--mu);
    font-size: var(--fs-sm);
  }
  .cmd {
    display: flex;
    align-items: flex-start;
    gap: 6px;
  }
  .cmd code {
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
    font-size: var(--fs-xs);
    color: var(--tx);
    background: var(--raise-2);
    border-radius: var(--radius-sm);
    padding-block: 7px;
    padding-inline: 9px;
  }
  .code {
    font-family: var(--font-mono);
    font-size: 13px;
  }
  .acts {
    display: flex;
    gap: 10px;
  }
  @media (max-width: 860px) {
    .wrap {
      padding-inline: 14px;
    }
  }
</style>
