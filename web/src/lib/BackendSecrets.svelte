<script lang="ts">
  import { backendErrorMessage } from "./errors";
  import { MAX_SECRET_BYTES, SECRET_NAME, secretsApi, type PageMeta, type SecretInfo } from "./api";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { fmtDateTime, t } from "./i18n.svelte";

  // A page's secrets (docs/page-backends.md, "Secrets"), the Secrets tab of
  // the Backend panel: the names the current version declares, and any set
  // but no longer declared, with whether each has a value. Owners set,
  // replace and remove values; editors see the list only. A value is never
  // shown: the server can't send one back, and what is typed here is cleared
  // as soon as it is saved. onmissing: the declared names without a value,
  // after each load, so the viewer's notice follows what is done here.
  let { page, onmissing }: { page: PageMeta; onmissing?: (names: string[]) => void } = $props();

  let owner = $derived(page.role === "owner");

  let secrets = $state<SecretInfo[] | null>(null);
  let loading = $state(false);
  let error = $state("");
  let done = $state("");

  // The row whose value is being typed (a name in the list), or "+" for a
  // new name; one at a time.
  let editing = $state<string | null>(null);
  let newName = $state("");
  let value = $state("");
  let saving = $state(false);
  let formError = $state("");
  let removing = $state<SecretInfo | null>(null);

  async function load() {
    loading = true;
    try {
      const r = await secretsApi.list(page.id);
      secrets = r.secrets ?? [];
      error = "";
      onmissing?.(secrets.filter((s) => s.declared && !s.set).map((s) => s.name));
    } catch (e) {
      error = backendErrorMessage(e);
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void page.id;
    // A new version may declare other names.
    void page.version;
    secrets = null;
    done = "";
    cancel();
    void load();
  });

  function edit(name: string) {
    editing = name;
    newName = "";
    value = "";
    formError = "";
    done = "";
  }

  function cancel() {
    editing = null;
    newName = "";
    value = "";
    formError = "";
  }

  const bytes = (s: string) => new TextEncoder().encode(s).length;

  // Says what is wrong before the server does: the same rules.
  function invalid(name: string, v: string): string {
    if (!SECRET_NAME.test(name))
      return t("bsec.badName");
    if (!v) return t("bsec.typeValue");
    if (bytes(v) > MAX_SECRET_BYTES) return t("bsec.tooLong");
    return "";
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    const name = editing === "+" ? newName.trim() : editing;
    if (!name || saving) return;
    const why = invalid(name, value);
    if (why) {
      formError = why;
      return;
    }
    const replaced = !!secrets?.find((s) => s.name === name)?.set;
    saving = true;
    formError = "";
    try {
      await secretsApi.set(page.id, name, value);
      // The value is the server's alone from here: nothing keeps it.
      cancel();
      done = replaced ? t("bsec.replaced", { name }) : t("bsec.set", { name });
      await load();
    } catch (err) {
      formError = backendErrorMessage(err);
    } finally {
      saving = false;
    }
  }

  async function remove() {
    const s = removing;
    if (!s) return;
    await secretsApi.remove(page.id, s.name);
    done = t("bsec.removed", { name: s.name });
  }

  function closeRemove(ok: boolean) {
    removing = null;
    if (ok) {
      error = "";
      void load();
    }
  }

  const fmt = (s: string) => fmtDateTime(s);
</script>

{#snippet valueForm(label: string)}
  <form class="vform" onsubmit={save} data-secret-form>
    {#if editing === "+"}
      <input
        class="input mono-in"
        bind:value={newName}
        placeholder={t("bsec.namePlaceholder")}
        aria-label={t("bsec.name")}
        autocomplete="off"
        autocapitalize="characters"
        spellcheck="false"
        maxlength={64}
        dir="ltr"
        oninput={() => (newName = newName.toUpperCase())}
      />
    {/if}
    <!-- A password field: not shown on screen, and not kept by the form. -->
    <input
      class="input mono-in"
      bind:value
      type="password"
      placeholder={t("bsec.value")}
      aria-label={t("bsec.valueLabel")}
      autocomplete="new-password"
      spellcheck="false"
    />
    {#if formError}<p class="error wrap" role="alert">{formError}</p>{/if}
    <div class="acts">
      <button type="submit" class="btn primary" disabled={saving || !value}>{saving ? t("viewer.saving") : label}</button>
      <button type="button" class="btn quiet" disabled={saving} onclick={cancel}>{t("common.cancel")}</button>
    </div>
  </form>
{/snippet}

<div data-backend-secrets class="pane">
  <p class="dim small">
    {t("bsec.intro")}
    {owner ? t("bsec.introOwner") : t("bsec.introEditor")}
  </p>

  {#if error}<p class="error wrap" role="alert">{error}</p>{/if}
  {#if done}<p class="ok wrap" role="status">{done}</p>{/if}

  {#if secrets}
    <ul>
      {#each secrets as s (s.name)}
        <li data-secret={s.name} data-set={s.set} data-declared={s.declared}>
          <div class="row">
            <div class="main">
              <div class="tags">
                <span class="mono name" dir="ltr">{s.name}</span>
                {#if s.set}
                  <span class="badge ok">{t("bsec.isSet")}</span>
                {:else}
                  <span class="badge warn">{t("bsec.notSet")}</span>
                {/if}
                {#if !s.declared}
                  <span class="badge" title={t("bsec.notDeclaredHint")}>{t("bsec.notDeclared")}</span>
                {/if}
              </div>
              {#if s.set && (s.updatedAt || s.updatedBy)}
                <div class="dim small wrap">
                  {s.updatedAt && s.updatedBy
                    ? t("bsec.setAtBy", { when: fmt(s.updatedAt), by: s.updatedBy })
                    : s.updatedAt
                      ? t("bsec.setAt", { when: fmt(s.updatedAt) })
                      : t("bsec.setBy", { by: s.updatedBy ?? "" })}
                </div>
              {:else if !s.set && s.declared}
                <div class="dim small">{owner ? t("bsec.needsYou") : t("bsec.needsOwner")}</div>
              {/if}
            </div>
            {#if owner && editing !== s.name}
              <div class="ra">
                <button class="link" aria-label={s.set ? t("bsec.replaceName", { name: s.name }) : t("bsec.setName", { name: s.name })} onclick={() => edit(s.name)}
                  >{s.set ? t("bsec.replace") : t("bsec.setAction")}</button
                >
                {#if s.set}
                  <button class="link danger-link" aria-label={t("bsec.removeName", { name: s.name })} onclick={() => (removing = s)}
                    >{t("common.remove")}</button
                  >
                {/if}
              </div>
            {/if}
          </div>
          {#if editing === s.name}
            {@render valueForm(s.set ? t("bsec.replace") : t("bsec.setAction"))}
          {/if}
        </li>
      {:else}
        <li class="dim">{t("bsec.none")}</li>
      {/each}
    </ul>
  {:else if loading}
    <p class="dim">{t("common.loading")}</p>
  {/if}

  {#if owner && secrets}
    <div>
      {#if editing === "+"}
        <p class="dim small">{t("bsec.undeclaredHint")}</p>
        {@render valueForm(t("bsec.setAction"))}
      {:else}
        <button class="btn" onclick={() => edit("+")}>{t("bsec.add")}</button>
      {/if}
    </div>
  {/if}
</div>

{#if removing}
  <ConfirmDialog title={t("bsec.removeTitle", { name: removing.name })} confirmLabel={t("common.remove")} danger run={remove} onclose={closeRemove}>
    <p>{t("bsec.removeBody", { name: removing.name })}</p>
    {#if removing.declared}
      <p class="muted">{t("bsec.removeDeclared")}</p>
    {/if}
  </ConfirmDialog>
{/if}

<style>
  .pane {
    flex: 1;
    min-block-size: 0;
    overflow-y: auto;
    padding-block: 0 24px;
    padding-inline: 16px;
    display: grid;
    gap: 12px;
    align-content: start;
    font-size: var(--fs-sm);
  }
  .small {
    font-size: var(--fs-xs);
  }
  .wrap {
    overflow-wrap: anywhere;
  }
  .ok {
    color: var(--ok);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border-block: 1px solid var(--line);
  }
  li {
    padding-block: 8px;
  }
  li + li {
    border-block-start: 1px solid var(--line);
  }
  .row {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }
  .main {
    flex: 1;
    min-inline-size: 0;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
  }
  .name {
    font-size: var(--fs-sm);
    overflow-wrap: anywhere;
  }
  .ra {
    display: flex;
    gap: 12px;
    flex: none;
    font-size: var(--fs-xs);
  }
  .danger-link {
    color: var(--mu);
  }
  .danger-link:hover {
    color: var(--bad);
  }
  .vform {
    margin-block-start: 8px;
    display: grid;
    gap: 8px;
  }
  .mono-in {
    font-family: var(--font-mono);
  }
  .acts {
    display: flex;
    align-items: center;
    gap: 8px;
  }
</style>
