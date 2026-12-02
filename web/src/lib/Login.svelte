<script lang="ts">
  import { t } from "./i18n.svelte";
  import Logo from "./Logo.svelte";

  let { error = "" }: { error?: string } = $props();

  // Back to where the link pointed once signed in.
  const login = "/auth/login?next=" + encodeURIComponent(location.pathname + location.search);
</script>

<div class="wrap">
  <div class="box">
    <div class="brand"><Logo class="logo" />Specola</div>
    <p class="muted">{t("login.prompt")}</p>
    <a href={login} class="btn primary big">{t("login.signIn")}</a>
    {#if error}<p class="error">{error}</p>{/if}
  </div>
</div>

<style>
  .wrap {
    min-block-size: 100dvh;
    display: grid;
    place-items: center;
    padding-inline: 20px;
  }
  .box {
    inline-size: 100%;
    max-inline-size: 360px;
    text-align: center;
    display: grid;
    gap: 12px;
    animation: fade-up 0.4s var(--ease);
  }
  .brand {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    font-weight: 600;
    font-size: 26px;
    letter-spacing: -0.01em;
  }
  .brand :global(.logo) {
    inline-size: 28px;
    block-size: 28px;
    color: var(--ac);
  }
  .muted {
    margin-block-end: 20px;
  }
  .big {
    min-block-size: 42px;
    font-size: var(--fs);
  }
</style>
