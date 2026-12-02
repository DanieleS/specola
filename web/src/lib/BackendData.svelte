<script lang="ts">
  import {
    api,
    type BackendData,
    type PageMeta,
    type Snapshot,
  } from "./api";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { backendErrorMessage } from "./errors";
  import { fmtBytes as formatBytes, fmtDate as dateOf, fmtDateTime, t } from "./i18n.svelte";
  import { describeSnapshot, kindLabel, MAX_MANUAL_SNAPSHOTS } from "./snapshots";

  // A page's backend data (docs/page-backends.md, "Data lifecycle"), the Data
  // tab of the Backend panel. Owners and editors see how much room it takes
  // and its snapshots, and export it; owners snapshot, restore, import and
  // reset it. Anyone who can view the page downloads or deletes their own
  // data. ondatachange: the live data changed, so the page shown is stale.
  let { page, ondatachange }: { page: PageMeta; ondatachange: () => void } = $props();

  let owner = $derived(page.role === "owner");
  let canEdit = $derived(page.role === "owner" || page.role === "editor");

  let data = $state<BackendData | null>(null);
  let loading = $state(false);
  let error = $state("");
  // What the last action did, said until the next one.
  let done = $state("");
  let label = $state("");
  let taking = $state(false);
  let downloading = $state(false);
  let progress = $state<number | null>(null);
  let picker = $state<HTMLInputElement>();

  type Ask =
    | { kind: "restore"; snap: Snapshot }
    | { kind: "delete"; snap: Snapshot }
    | { kind: "import"; file: File }
    | { kind: "wipe"; scope: "shared" | "users" }
    | { kind: "my-data" };
  let ask = $state<Ask | null>(null);

  let manual = $derived(data?.snapshots.filter((s) => s.kind === "manual").length ?? 0);

  async function load() {
    if (!canEdit) return;
    loading = true;
    try {
      data = await api.backendData(page.id);
      error = "";
    } catch (e) {
      error = backendErrorMessage(e);
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void page.id;
    data = null;
    done = "";
    void load();
  });

  async function takeSnapshot(e: SubmitEvent) {
    e.preventDefault();
    const l = label.trim();
    if (!l) return;
    taking = true;
    done = "";
    error = "";
    try {
      await api.createSnapshot(page.id, l);
      label = "";
      done = t("bdata.taken", { label: l });
      await load();
    } catch (err) {
      error = backendErrorMessage(err);
    } finally {
      taking = false;
    }
  }

  async function downloadMyData() {
    downloading = true;
    done = "";
    error = "";
    try {
      const blob = await api.myData(page.id);
      save(blob, `${fileTitle(page.name)}-my-data.sqlite`);
    } catch (e) {
      error = backendErrorMessage(e);
    } finally {
      downloading = false;
    }
  }

  // A file name from the page's title, as the server makes it for its own
  // downloads (here the blob comes without one).
  const fileTitle = (t: string) => t.trim().replace(/[\u0000-\u001f\u007f/\\"]/g, "_") || "page";

  function save(blob: Blob, name: string) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
  }

  function picked() {
    const file = picker?.files?.[0];
    if (picker) picker.value = "";
    if (file) ask = { kind: "import", file };
  }

  // Runs what the dialog asked for; it throws to have the dialog say why.
  async function run() {
    const a = ask;
    if (!a) return;
    switch (a.kind) {
      case "restore": {
        const r = await api.restoreSnapshot(page.id, a.snap.id);
        done = t("bdata.restored", { from: describeSnapshot(a.snap), kind: kindLabel(r.before.kind), when: fmt(r.before.createdAt) });
        ondatachange();
        break;
      }
      case "delete":
        await api.deleteSnapshot(page.id, a.snap.id);
        done = t("bdata.deleted", { what: describeSnapshot(a.snap) });
        break;
      case "import": {
        progress = 0;
        try {
          await api.importBackend(page.id, a.file, (f) => (progress = f));
        } finally {
          progress = null;
        }
        done = t("bdata.imported", { file: a.file.name, kind: kindLabel("before-import") });
        ondatachange();
        break;
      }
      case "wipe":
        await api.wipeBackend(page.id, a.scope);
        done = a.scope === "shared" ? t("bdata.wipedShared", { kind: kindLabel("before-wipe") }) : t("bdata.wipedUsers", { kind: kindLabel("before-wipe") });
        ondatachange();
        break;
      case "my-data":
        await api.deleteMyData(page.id);
        done = t("bdata.myDeleted");
        ondatachange();
        break;
    }
  }

  function closeAsk(ok: boolean) {
    ask = null;
    if (ok) {
      error = "";
      void load();
    }
  }

  const fmt = (s: string) => fmtDateTime(s);
  const fmtDate = (s: string) => dateOf(s, "long");
  const pct = (used: number, limit: number) => (limit > 0 ? Math.min(100, (used / limit) * 100) : 0);
  const barTone = (p: number) => (p >= 99 ? "bad" : p >= 90 ? "warn" : "ok");
</script>

<div data-backend-data class="pane">
  {#if page.backendPurgeAt}
    <p data-purge-notice class="purge">
      {t("bdata.purge", { date: fmtDate(page.backendPurgeAt) })}
      {#if canEdit}{t("bdata.purgeKeep")}{/if}
    </p>
  {/if}
  {#if !page.backend}
    <p class="pad dim small">{t("bdata.noBackend")}</p>
  {/if}

  {#if error}<p class="pad error wrap" role="alert">{error}</p>{/if}
  {#if done}<p class="pad ok wrap" role="status">{done}</p>{/if}

  {#if canEdit}
    <section aria-label={t("bdata.usage")}>
      <h3>{t("bdata.usage")}</h3>
      {#if data}
        {@const u = data.usage}
        {#each [{ key: "data", name: t("bdata.data"), used: u.pageBytes, limit: u.pageLimit }, { key: "snapshots", name: t("bdata.snapshots"), used: u.snapshotBytes, limit: u.snapshotLimit }] as m (m.key)}
          {@const p = pct(m.used, m.limit)}
          <div class="meter" data-usage={m.key}>
            <div class="mrow">
              <span>{m.name}</span><span>{t("bdata.of", { used: formatBytes(m.used), limit: formatBytes(m.limit) })}</span>
            </div>
            <div class="track" role="meter" aria-label={t("bdata.used", { what: m.name })} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(p)}>
              <div class="fill {barTone(p)}" style:inline-size="{p}%"></div>
            </div>
          </div>
        {/each}
      {:else if loading}
        <p class="dim">{t("common.loading")}</p>
      {/if}
      <div class="acts">
        <a class="btn" href={api.backendExportUrl(page.id)} download title={t("bdata.exportHint")}>{t("bdata.export")}</a>
        {#if owner}
          <button class="btn" onclick={() => picker?.click()}>{t("bdata.importAction")}</button>
          <input bind:this={picker} type="file" accept=".zip,application/zip" hidden onchange={picked} />
        {/if}
      </div>
    </section>

    <section aria-label={t("bdata.snapshots")}>
      <h3>{t("bdata.snapshots")}</h3>
      {#if owner}
        <form class="row" onsubmit={takeSnapshot}>
          <input class="input grow" bind:value={label} maxlength={100} placeholder={t("bdata.labelPlaceholder")} aria-label={t("bdata.label")} />
          <button type="submit" class="btn" disabled={taking || !label.trim()}>{taking ? t("bdata.taking") : t("bdata.take")}</button>
        </form>
        <p class="dim small">{t("bdata.manualCount", { n: manual, max: MAX_MANUAL_SNAPSHOTS })}</p>
      {/if}
      {#if data}
        <ul>
          {#each data.snapshots as s (s.id)}
            <li data-snapshot={s.id} data-kind={s.kind}>
              <div class="main">
                <div class="tags">
                  <span class="badge">{kindLabel(s.kind)}</span>
                  {#if s.kind === "manual" && s.label}<span class="wrap" dir="auto">{s.label}</span>{/if}
                  {#if s.kind === "version" && s.version}<span>{t("bdata.asLeft", { v: s.version })}</span>{/if}
                </div>
                <div class="dim small">{fmt(s.createdAt)} · {formatBytes(s.sizeBytes)}</div>
              </div>
              {#if owner}
                <div class="ra">
                  <button class="link" onclick={() => (ask = { kind: "restore", snap: s })}>{t("bdata.restore")}</button>
                  {#if s.kind === "manual"}
                    <button
                      class="link danger-link"
                      aria-label={t("bdata.deleteSnapshot", { name: s.label ?? s.id })}
                      onclick={() => (ask = { kind: "delete", snap: s })}>{t("common.delete")}</button
                    >
                  {/if}
                </div>
              {/if}
            </li>
          {:else}
            <li class="dim">{t("bdata.noSnapshots")}</li>
          {/each}
        </ul>
      {/if}
    </section>

    {#if owner}
      <section aria-label={t("bdata.reset")}>
        <h3>{t("bdata.reset")}</h3>
        <p class="dim small">{t("bdata.resetHint")}</p>
        <div class="acts">
          <button class="btn danger-out" onclick={() => (ask = { kind: "wipe", scope: "shared" })}>{t("bdata.resetShared")}</button>
          <button class="btn danger-out" onclick={() => (ask = { kind: "wipe", scope: "users" })}>{t("bdata.resetUsers")}</button>
        </div>
      </section>
    {/if}
  {/if}

  <section aria-label={t("bdata.myData")}>
    <h3>{t("bdata.myData")}</h3>
    <p class="dim small">{t("bdata.myDataHint")}</p>
    <div class="acts">
      <button class="btn" disabled={downloading} onclick={downloadMyData}>{downloading ? t("bdata.downloading") : t("bdata.download")}</button>
      <button class="btn danger-out" onclick={() => (ask = { kind: "my-data" })}>{t("bdata.deleteMine")}</button>
    </div>
  </section>
</div>

{#if ask?.kind === "restore"}
  <ConfirmDialog title={t("bdata.restoreTitle")} confirmLabel={t("bdata.restoreData")} {run} onclose={closeAsk}>
    <p>{t("bdata.restoreWhat", { what: describeSnapshot(ask.snap), when: fmt(ask.snap.createdAt) })}</p>
    <p>{t("bdata.restoreBody")}</p>
    <p class="muted">{t("bdata.restoreSafe", { kind: kindLabel("before-restore") })}</p>
  </ConfirmDialog>
{:else if ask?.kind === "delete"}
  <ConfirmDialog title={t("bdata.deleteTitle")} confirmLabel={t("common.delete")} danger {run} onclose={closeAsk}>
    <p>{t("bdata.deleteBody", { what: describeSnapshot(ask.snap), when: fmt(ask.snap.createdAt) })}</p>
    <p class="muted">{t("bdata.deleteSafe")}</p>
  </ConfirmDialog>
{:else if ask?.kind === "import"}
  <ConfirmDialog title={t("bdata.importTitle")} confirmLabel={t("bdata.import")} {progress} {run} onclose={closeAsk}>
    <p>{t("bdata.importWhat", { file: ask.file.name, size: formatBytes(ask.file.size) })}</p>
    <p>{t("bdata.importBody")}</p>
    <p class="muted">{t("bdata.importSafe", { kind: kindLabel("before-import") })}</p>
  </ConfirmDialog>
{:else if ask?.kind === "wipe"}
  <ConfirmDialog
    title={ask.scope === "shared" ? t("bdata.wipeSharedTitle") : t("bdata.wipeUsersTitle")}
    confirmLabel={t("bdata.resetAction")}
    danger
    typeToConfirm={page.name}
    {run}
    onclose={closeAsk}
  >
    <p>{ask.scope === "shared" ? t("bdata.wipeSharedBody") : t("bdata.wipeUsersBody")}</p>
    <p class="muted">{t("bdata.wipeSafe", { kind: kindLabel("before-wipe") })}</p>
  </ConfirmDialog>
{:else if ask?.kind === "my-data"}
  <ConfirmDialog title={t("bdata.deleteMineTitle")} confirmLabel={t("bdata.deleteMineAction")} danger {run} onclose={closeAsk}>
    <p>{t("bdata.deleteMineBody")}</p>
    <p class="muted">{t("bdata.deleteMineSafe")}</p>
  </ConfirmDialog>
{/if}

<style>
  .pane {
    flex: 1;
    min-block-size: 0;
    overflow-y: auto;
    padding-block-end: 24px;
    font-size: var(--fs-sm);
  }
  .pad {
    padding-block: 0 12px;
    padding-inline: 16px;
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
  .purge {
    margin-block: 0 12px;
    margin-inline: 16px;
    padding-block: 8px;
    padding-inline: 12px;
    border-radius: var(--radius);
    background: var(--bad-a);
    color: var(--bad);
  }
  section {
    padding-block: 12px;
    padding-inline: 16px;
    border-block-start: 1px solid var(--line);
    display: grid;
    gap: 8px;
  }
  h3 {
    font-size: var(--fs-xs);
    font-weight: 600;
    color: var(--mu-2);
  }
  .meter {
    display: grid;
    gap: 4px;
  }
  .mrow {
    display: flex;
    justify-content: space-between;
    font-size: var(--fs-xs);
    color: var(--mu);
  }
  .track {
    block-size: 6px;
    border-radius: 3px;
    background: var(--line-2);
    overflow: hidden;
  }
  .fill {
    block-size: 100%;
  }
  .fill.ok {
    background: var(--ok);
  }
  .fill.warn {
    background: var(--warn);
  }
  .fill.bad {
    background: var(--bad);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .row {
    display: flex;
    gap: 8px;
  }
  .grow {
    flex: 1;
    min-inline-size: 0;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding-block: 8px;
  }
  li + li {
    border-block-start: 1px solid var(--line);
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
  .danger-out {
    color: var(--bad);
    border-color: color-mix(in srgb, var(--bad) 40%, transparent);
  }
</style>
