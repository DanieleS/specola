<script lang="ts">
  import { api, MAX_PREFERENCE_CHARS, type PublishMode, type StyleRef } from "./api";
  import * as offline from "./offline.svelte";
  import { i18n, languageName, pseudoOffered, setLocale, t } from "./i18n.svelte";
  import StyleRefPicker from "./StyleRefPicker.svelte";
  import { setTheme, theme, type ThemeChoice } from "./theme.svelte";
  import PageBar from "./ui/PageBar.svelte";

  let loading = $state(true);
  let mode = $state<PublishMode>("auto");
  let text = $state("");
  let styleRef = $state<StyleRef | null>(null);
  // The stored reference, kept while the user doesn't remove it even when the
  // page can't be seen any more (then it doesn't count).
  let storedId = $state<string | null>(null);
  let busy = $state(false);
  let error = $state("");
  let saved = $state("");

  // Characters as the server counts them (code points).
  let count = $derived([...text].length);
  let tooLong = $derived(count > MAX_PREFERENCE_CHARS);

  api
    .preferences()
    .then((p) => {
      mode = p.mode;
      text = p.text;
      styleRef = p.styleRef;
      storedId = p.styleRefId;
    })
    .catch((e) => (error = e instanceof Error ? e.message : String(e)))
    .finally(() => (loading = false));

  async function save(e: Event) {
    e.preventDefault();
    busy = true;
    error = "";
    saved = "";
    try {
      const p = await api.setPreferences({ mode, text, styleRefId: styleRef?.id ?? storedId });
      text = p.text;
      styleRef = p.styleRef;
      storedId = p.styleRefId;
      saved = t("settings.saved");
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  let modes = $derived<{ value: PublishMode; title: string; desc: string }[]>([
    { value: "auto", title: t("settings.modeAuto"), desc: t("settings.modeAutoDesc") },
    { value: "bundle", title: t("settings.modeBundle"), desc: t("settings.modeBundleDesc") },
  ]);
  let languages = $derived([...i18n.available, ...(pseudoOffered() ? ["en-XA", "ar-XB"] : [])]);
  const themes: { value: ThemeChoice; key: Parameters<typeof t>[0] }[] = [
    { value: "system", key: "settings.themeSystem" },
    { value: "dark", key: "settings.themeDark" },
    { value: "light", key: "settings.themeLight" },
  ];
</script>

<PageBar title={t("nav.settings")} />

<div class="wrap">
  <section class="card" aria-labelledby="look-title">
    <h2 id="look-title">{t("settings.appearance")}</h2>
    <div class="two">
      <label class="field">
        <span>{t("settings.language")}</span>
        <select class="select" value={i18n.locale} onchange={(e) => setLocale(e.currentTarget.value)}>
          {#each languages as code (code)}
            <option value={code}>{languageName(code)}</option>
          {/each}
        </select>
      </label>
      <div class="field" role="radiogroup" aria-labelledby="theme-title">
        <span id="theme-title">{t("settings.theme")}</span>
        <div class="seg">
          {#each themes as th (th.value)}
            <label class:on={theme.choice === th.value}>
              <input type="radio" name="theme" value={th.value} checked={theme.choice === th.value} onchange={() => setTheme(th.value)} />
              {t(th.key)}
            </label>
          {/each}
        </div>
      </div>
    </div>
    <p class="dim small">{t("settings.appearanceHint")}</p>
  </section>

  <h2 class="group">{t("settings.agents")}</h2>
  <p class="muted intro">
    {t("settings.agentsIntro")}
    <a href="/connect" class="link">{t("settings.connectOne")}</a>
  </p>

  {#if loading}
    <p class="dim">{t("common.loading")}</p>
  {:else}
    <form onsubmit={save} class="form">
      <section class="card">
        <h3 id="mode-title">{t("settings.howToPublish")}</h3>
        <div class="modes" role="radiogroup" aria-labelledby="mode-title">
          {#each modes as m (m.value)}
            <label class="mode" class:on={mode === m.value}>
              <input type="radio" name="mode" value={m.value} bind:group={mode} />
              <span>
                <span class="mt">{m.title}</span>
                <span class="md">{m.desc}</span>
              </span>
            </label>
          {/each}
        </div>
      </section>

      <section class="card">
        <div class="head">
          <h3><label for="prefs-text">{t("settings.stack")}</label></h3>
          <span class="dim small">{t("settings.stackHint")}</span>
        </div>
        <textarea id="prefs-text" class="textarea code" bind:value={text} rows="10" placeholder={t("settings.stackPlaceholder")}></textarea>
        <div class="count">
          <span>{t("settings.stackIdeas")}</span>
          <span class:error={tooLong}>{count} / {MAX_PREFERENCE_CHARS}</span>
        </div>
      </section>

      <section class="card">
        <h3>{t("conv.styleRef")}</h3>
        <p class="muted small">{t("settings.styleRefHint")}</p>
        <StyleRefPicker
          value={styleRef}
          {storedId}
          onchange={(r) => {
            styleRef = r;
            storedId = r?.id ?? null;
          }}
        />
      </section>

      {#if error}<p class="error">{error}</p>{/if}
      <div class="acts">
        <button type="submit" disabled={busy || tooLong || !offline.net.online} class="btn primary">{t("common.save")}</button>
        {#if saved}<span class="muted small" role="status">{saved}</span>{/if}
        {#if !offline.net.online}<span class="muted small">{t("settings.offline")}</span>{/if}
      </div>
    </form>
  {/if}
</div>

<style>
  .wrap {
    inline-size: 100%;
    max-inline-size: 760px;
    margin-inline: auto;
    padding-block: 24px 80px;
    padding-inline: 24px;
    display: grid;
    gap: 16px;
    align-content: start;
  }
  .card {
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--raise);
    padding: 18px;
    display: grid;
    gap: 12px;
  }
  h2 {
    font-size: var(--fs);
    font-weight: 600;
  }
  .group {
    margin-block-start: 18px;
    font-size: var(--fs-lg);
  }
  h3 {
    font-size: var(--fs);
    font-weight: 600;
  }
  .intro {
    font-size: var(--fs-sm);
    margin-block-start: -8px;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 14px;
  }
  .seg {
    display: flex;
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
    overflow: hidden;
    min-block-size: 34px;
  }
  .seg label {
    flex: 1;
    display: grid;
    place-items: center;
    cursor: pointer;
    font-size: var(--fs-sm);
    color: var(--mu);
    padding-inline: 8px;
    transition:
      background var(--fast),
      color var(--fast);
  }
  .seg label.on {
    background: var(--raise-2);
    color: var(--tx);
  }
  .seg input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .seg label:has(input:focus-visible) {
    outline: 2px solid var(--ac);
    outline-offset: -2px;
  }
  .small {
    font-size: var(--fs-xs);
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .modes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: 10px;
  }
  .mode {
    display: flex;
    gap: 12px;
    padding: 12px;
    border-radius: var(--radius);
    border: 1px solid var(--line-2);
    cursor: pointer;
    transition:
      border-color var(--fast),
      background var(--fast);
  }
  .mode:hover {
    border-color: var(--ctl);
  }
  .mode.on {
    border-color: var(--ac);
    background: var(--ac-a);
  }
  .mode input {
    margin-block-start: 3px;
    accent-color: var(--ac);
  }
  .mt {
    display: block;
    font-weight: 500;
    font-size: var(--fs-sm);
  }
  .md {
    display: block;
    font-size: var(--fs-xs);
    color: var(--mu);
    margin-block-start: 2px;
    line-height: 1.5;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
  }
  .code {
    font-family: var(--font-mono);
    font-size: 13px;
    inline-size: 100%;
  }
  .count {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 8px;
    font-size: var(--fs-xs);
    color: var(--mu-2);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  @media (max-width: 860px) {
    .wrap {
      padding-inline: 14px;
    }
  }
</style>
