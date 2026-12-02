<script lang="ts">
  // How a page's app looks once installed (docs/page-apps.md, "Author
  // settings"): name, colors, display and icon, for the page's editors.
  // Every field left empty takes its default, shown as the placeholder.
  import { api, type AppDisplay, type AppOrientation, type AppSettings } from "./api";
  import { t } from "./i18n.svelte";
  import Dialog from "./ui/Dialog.svelte";

  let { id, onclose }: { id: string; onclose: () => void } = $props();

  let app = $state<AppSettings | null>(null);
  let error = $state("");
  let busy = $state(false);
  let saved = $state(false);

  let name = $state("");
  let shortName = $state("");
  let display = $state<AppDisplay | "">("");
  let orientation = $state<AppOrientation | "">("");
  let themeColor = $state("");
  let backgroundColor = $state("");
  let iconMaskable = $state(false);

  function fill(a: AppSettings) {
    app = a;
    name = a.settings.name ?? "";
    shortName = a.settings.shortName ?? "";
    display = a.settings.display ?? "";
    orientation = a.settings.orientation ?? "";
    themeColor = a.settings.themeColor ?? "";
    backgroundColor = a.settings.backgroundColor ?? "";
    iconMaskable = a.settings.iconMaskable;
  }

  $effect(() => {
    api.appSettings(id).then(fill, (e) => (error = e instanceof Error ? e.message : String(e)));
  });

  async function act(f: () => Promise<AppSettings>) {
    busy = true;
    error = "";
    saved = false;
    try {
      fill(await f());
      saved = true;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  const orNull = (v: string) => (v.trim() === "" ? null : v.trim());
  function save(e: SubmitEvent) {
    e.preventDefault();
    void act(() =>
      api.setAppSettings(id, {
        name: orNull(name),
        shortName: orNull(shortName),
        display: (display || null) as AppDisplay | null,
        orientation: (orientation || null) as AppOrientation | null,
        themeColor: orNull(themeColor)?.toLowerCase() ?? null,
        backgroundColor: orNull(backgroundColor)?.toLowerCase() ?? null,
        iconMaskable,
      }),
    );
  }

  function upload(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    input.value = "";
    if (f) void act(() => api.setAppIcon(id, f));
  }

  const close = () => !busy && onclose();
  const hex = /^#[0-9a-fA-F]{6}$/;
</script>

<Dialog title={t("appSettings.title")} onclose={close} locked={busy} attrs={{ "data-app-settings": true }}>
  <p class="dim small">{t("appSettings.intro")}</p>

  {#if !app}
    <p class="muted">{error || t("common.loading")}</p>
  {:else}
    {@const a = app}
    <div class="icon-row">
      <img src={a.effective.icon} alt={t("appSettings.iconAlt")} width="64" height="64" class="ic" />
      {#if a.effective.iconMaskable}
        <img src={a.effective.icon} alt={t("appSettings.iconMaskedAlt")} width="64" height="64" class="ic masked" />
      {/if}
      <div class="who">
        <div class="truncate name">{a.effective.name}</div>
        <div class="truncate muted">{a.effective.shortName} · {a.effective.display}</div>
        {#if a.canEdit}
          <div class="ic-acts">
            <label class="link upload">
              {t("appSettings.uploadIcon")}
              <input type="file" accept="image/png" class="sr-only" disabled={busy} onchange={upload} data-app-icon-input />
            </label>
            {#if a.settings.icon}
              <button type="button" class="link" disabled={busy} onclick={() => act(() => api.deleteAppIcon(id))}>{t("appSettings.generated")}</button>
            {/if}
          </div>
          <p class="dim tiny">{t("appSettings.iconHint")}</p>
        {/if}
      </div>
    </div>

    <form id="app-form" onsubmit={save} class="form">
      <fieldset disabled={!a.canEdit || busy}>
        <label class="field">
          <span>{t("appSettings.name")}</span>
          <input class="input" bind:value={name} maxlength="60" placeholder={a.effective.name} data-app-name />
        </label>
        <label class="field">
          <span>{t("appSettings.shortName")} <span class="dim">{t("appSettings.shortNameHint")}</span></span>
          <input class="input" bind:value={shortName} maxlength="12" placeholder={a.effective.shortName} />
        </label>
        <div class="grid">
          <label class="field">
            <span>{t("appSettings.display")}</span>
            <select class="select" bind:value={display}>
              <option value="">{t("appSettings.displayDefault")}</option>
              <option value="standalone">{t("appSettings.standalone")}</option>
              <option value="fullscreen">{t("appSettings.fullscreen")}</option>
              <option value="minimal-ui">{t("appSettings.minimal")}</option>
            </select>
          </label>
          <label class="field">
            <span>{t("appSettings.orientation")}</span>
            <select class="select" bind:value={orientation}>
              <option value="">{t("appSettings.any")}</option>
              <option value="portrait">{t("appSettings.portrait")}</option>
              <option value="landscape">{t("appSettings.landscape")}</option>
            </select>
          </label>
          {#each [{ label: t("appSettings.themeColor"), get: () => themeColor, set: (v: string) => (themeColor = v), ph: a.effective.themeColor }, { label: t("appSettings.backgroundColor"), get: () => backgroundColor, set: (v: string) => (backgroundColor = v), ph: a.effective.backgroundColor }] as c (c.label)}
            <label class="field">
              <span>{c.label}</span>
              <span class="color">
                <input
                  type="color"
                  value={hex.test(c.get()) ? c.get() : c.ph}
                  oninput={(e) => c.set(e.currentTarget.value)}
                  aria-label={t("appSettings.pick", { what: c.label })}
                />
                <input class="input grow" value={c.get()} oninput={(e) => c.set(e.currentTarget.value)} placeholder={c.ph} maxlength="7" />
              </span>
            </label>
          {/each}
        </div>
        <label class="check">
          <input type="checkbox" bind:checked={iconMaskable} />
          <span>{t("appSettings.maskable")} <span class="dim">{t("appSettings.maskableHint")}</span></span>
        </label>
      </fieldset>

      {#if error}<p class="error" role="alert">{error}</p>{/if}
      {#if saved && !error}<p class="ok" role="status">{t("appSettings.saved")}</p>{/if}
    </form>
  {/if}

  {#snippet footer()}
    {#if app?.canEdit}
      <button type="button" class="btn quiet" disabled={busy} onclick={() => act(() => api.resetApp(id))}>{t("appSettings.reset")}</button>
      <span class="sp"></span>
      <button type="submit" form="app-form" disabled={busy} class="btn primary" data-app-save>{busy ? t("viewer.saving") : t("common.save")}</button>
    {:else if app}
      <span class="dim">{t("appSettings.editorsOnly")}</span>
    {/if}
  {/snippet}
</Dialog>

<style>
  .small {
    font-size: var(--fs-xs);
  }
  .tiny {
    font-size: 11px;
  }
  .icon-row {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .ic {
    inline-size: 64px;
    block-size: 64px;
    border-radius: 14px;
    flex: none;
  }
  .ic.masked {
    border-radius: 0;
    clip-path: circle(40% at 50% 50%);
  }
  .who {
    min-inline-size: 0;
    font-size: var(--fs-sm);
    display: grid;
    gap: 2px;
  }
  .name {
    font-weight: 500;
  }
  .ic-acts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    font-size: var(--fs-xs);
    margin-block-start: 4px;
  }
  .upload {
    cursor: pointer;
  }
  .form,
  fieldset {
    display: grid;
    gap: 12px;
  }
  fieldset {
    border: 0;
    margin: 0;
    padding: 0;
    min-inline-size: 0;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 12px;
  }
  .color {
    display: flex;
    gap: 8px;
  }
  .color input[type="color"] {
    inline-size: 40px;
    block-size: 34px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--line-2);
    background: transparent;
    padding: 2px;
    flex: none;
  }
  .grow {
    flex: 1;
  }
  .ok {
    color: var(--ok);
  }
  .sp {
    flex: 1;
  }
</style>
