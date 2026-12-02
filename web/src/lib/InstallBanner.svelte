<script lang="ts">
  // Offers to install the page app this tab shows (docs/page-apps.md,
  // "SPA"): the browser's own prompt where it has one, the Share menu's "Add
  // to Home Screen" on iOS. Never shown in the installed app, nor once
  // dismissed.
  import { t } from "./i18n.svelte";
  import { install, ios, standalone } from "./install.svelte";
  import Icon from "./ui/Icon.svelte";

  let { name, key }: { name: string; key: string } = $props();

  const storageKey = $derived(`specola:install-dismissed:${key}`);
  let dismissed = $state(false);
  $effect(() => {
    try {
      dismissed = localStorage.getItem(storageKey) === "1";
    } catch {
      dismissed = false;
    }
  });
  const onIOS = ios();
  let show = $derived(!standalone() && !dismissed && !install.installed && (!!install.prompt || onIOS));

  function dismiss() {
    dismissed = true;
    try {
      localStorage.setItem(storageKey, "1");
    } catch {
      // Not remembered: shown again next time.
    }
  }

  async function prompt() {
    const p = install.prompt;
    if (!p) return;
    install.prompt = null;
    await p.prompt();
  }
</script>

{#if show}
  <div data-install-banner role="region" aria-label={t("install.label")} class="banner">
    <span class="txt">
      {#if install.prompt}
        {t("install.prompt", { name })}
      {:else}
        {t("install.ios", { name })}
      {/if}
    </span>
    {#if install.prompt}
      <button class="btn primary" onclick={prompt}>{t("install.install")}</button>
    {/if}
    <button class="icon-btn" aria-label={t("common.close")} onclick={dismiss}><Icon name="close" /></button>
  </div>
{/if}

<style>
  .banner {
    position: fixed;
    inset-block-end: 12px;
    inset-inline: 0;
    margin-inline: auto;
    z-index: 20;
    inline-size: min(28rem, calc(100% - 2rem));
    display: flex;
    align-items: center;
    gap: 12px;
    padding-block: 8px;
    padding-inline: 12px 6px;
    border-radius: 12px;
    background: var(--glass);
    backdrop-filter: blur(10px);
    border: 1px solid var(--line-2);
    box-shadow: var(--shadow);
    font-size: var(--fs-sm);
    animation: fade-up 0.4s var(--spring);
  }
  .txt {
    flex: 1;
    min-inline-size: 0;
  }
</style>
