<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import {
    api,
    secretsMissing,
    Unauthorized,
    type PageMeta,
    type Snapshot,
    type VersionInfo,
  } from "./api";
  import BackendPanel, { type BackendTab } from "./BackendPanel.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { backendErrorMessage } from "./errors";
  import { backends, refreshBackends } from "./backends.svelte";
  import * as offline from "./offline.svelte";
  import { lastGalleryHref } from "./gallerynav";
  import { fmtBytes, fmtDate, fmtDateTime, fmtRelative, t } from "./i18n.svelte";
  import { archiveItem, changed, copyLink as copyItemLink, library, markSeen, toggleFavorite as toggleFav } from "./library.svelte";
  import { navigate } from "./router.svelte";
  import { captureThumbnail } from "./thumbnail";
  import Icon from "./ui/Icon.svelte";
  import Menu, { type MenuItem } from "./ui/Menu.svelte";
  import ShareSummary from "./ui/ShareSummary.svelte";
  import { toast, toastError } from "./ui/toast.svelte";
  import AppSettings from "./AppSettings.svelte";
  import PageFrame, { viewSrc } from "./PageFrame.svelte";
  import ShareDialog from "./ShareDialog.svelte";
  import { versionSnapshot } from "./snapshots";

  let { id }: { id: string } = $props();

  let meta = $state<PageMeta | null>(null);
  let error = $state("");
  let sharing = $state(false);
  // The App settings dialog (docs/page-apps.md, "Author settings").
  let appOpen = $state(false);
  // The side panel open, if any.
  let panel = $state<"history" | "backend" | null>(null);
  // The Backend panel's tab, kept while it is closed and set by the
  // missing-secrets notice.
  let backendTab = $state<BackendTab>("log");
  let historyOpen = $derived(panel === "history");
  let versions = $state<VersionInfo[]>([]);
  let viewing = $state<number | null>(null); // an older version, or null for current
  let busy = $state(false);
  // A backend call was refused because a newer version is current.
  let superseded = $state(false);
  // Restoring a version whose data was kept: asks whether to restore it too.
  let restoreAsk = $state<{ from: number; snap: Snapshot } | null>(null);
  let withData = $state(false);
  // The version was restored but its data wasn't: said until dismissed.
  let dataFailed = $state("");
  // Bumped to load the frame again when the version shown stays the same.
  let reloads = $state(0);

  let kept = $derived(offline.index.pages[id]);
  // Without the server, show the copy this device keeps: the version asked
  // for, else the current one if kept, else the latest kept.
  let readOffline = $derived(!!meta && (meta.offline || !offline.net.online));
  let shown = $derived(
    viewing ??
      (readOffline && kept && meta && !kept.versions.includes(meta.version) ? kept.versions.at(-1) : meta?.version),
  );
  // A page with a backend (docs/page-backends.md, "Versions") can only be
  // opened at its current version: an older one is history, shown as a
  // notice rather than loaded (the server would answer 410).
  let closed = $derived(!!shown && isClosed(shown));
  // Only the current version can have a backend that runs.
  let hasBackend = $derived(!!meta?.backend && shown === meta.version);
  // For "Open raw": the frame (PageFrame) loads the same.
  let src = $derived(meta && shown && !readOffline && !closed ? viewSrc(meta.viewUrl, shown) : "");
  let saving = $state(false);
  let canEdit = $derived(meta?.role === "owner" || meta?.role === "editor");
  // The Backend panel (docs/page-backends.md, "Data lifecycle"): for a page
  // with a backend, or with data a backend left, while backends may be on.
  let hasPanel = $derived(
    !!meta && (!!meta.backend || !!meta.backendData) && !readOffline && (backends.enabled || !backends.known),
  );
  // Secrets the backend declares and nobody has set (docs/page-backends.md,
  // "Secrets"): told to owners and editors, who can set them or ask.
  let missingSecrets = $derived(hasBackend && canEdit && !readOffline ? secretsMissing(meta) : []);
  function openSecrets() {
    backendTab = "secrets";
    panel = "backend";
  }
  // The Secrets tab loaded them: the notice follows without asking again.
  function setMissing(names: string[]) {
    if (meta) (meta as PageMeta & { backendSecretsMissing?: string[] }).backendSecretsMissing = names;
  }
  function isClosed(n: number) {
    if (!meta || n === meta.version) return false;
    const v = versions.find((x) => x.version === n);
    if (v?.viewable !== undefined) return !v.viewable;
    return !!meta.backend || !!v?.backend;
  }
  let shownBundle = $derived(
    versions.find((x) => x.version === shown)?.bundle ??
      (shown === meta?.version ? !!meta?.bundle : !!shown && offline.isBundle(id, shown)),
  );

  function load() {
    api
      .pageMeta(id)
      .then((m) => (meta = m))
      .catch((e) => {
        // Never read online, but kept: enough to show it.
        const k = offline.index.pages[id];
        if (k && !(e instanceof Unauthorized)) meta = offline.keptMeta(k);
        else error = String(e);
      });
    if (historyOpen) loadVersions();
  }

  function loadVersions() {
    api
      .versions(id)
      .then((v) => (versions = v))
      .catch((e) => {
        if (!readOffline) error = String(e);
        // Offline with no copy of the history: list what is kept.
        else versions = (kept?.versions ?? []).slice().reverse().map((v) => ({ version: v, sizeBytes: 0, createdAt: "" }));
      });
  }

  $effect(() => {
    meta = null;
    error = "";
    viewing = null;
    superseded = false;
    load();
  });

  // Whether the runner is up changes: ask again when a page needs it.
  $effect(() => {
    if (meta?.backend && !readOffline) untrack(() => void refreshBackends());
  });

  // Online, keep what is shown for offline. Untracked: keeping updates the
  // index, which must not start this again.
  $effect(() => {
    const m = meta;
    const v = shown;
    if (!m || !v || readOffline || isClosed(v)) return;
    untrack(() => offline.keep(m, v)).catch((e) => console.warn("keep offline:", e));
  });

  async function togglePinned() {
    if (!meta) return;
    saving = true;
    try {
      await offline.setPinned(meta, !kept?.pinned);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      saving = false;
    }
  }

  function toggleHistory() {
    panel = panel === "history" ? null : "history";
    if (panel === "history") loadVersions();
  }

  // After a call was refused as superseded: the current version again, in a
  // new frame (as on any change of version), never by navigating the old one.
  async function reload() {
    superseded = false;
    const before = shown;
    try {
      meta = await api.pageMeta(id);
      viewing = null;
      if (meta.version === before) reloads++;
      if (panel === "history") loadVersions();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  // Restore makes a new current version from an older one. On a backend
  // page, an owner may also bring back the data that version left, when a
  // snapshot of it was kept (docs/page-backends.md, "Versions").
  async function restore() {
    if (viewing === null || !meta) return;
    const from = viewing;
    let snap: Snapshot | undefined;
    busy = true;
    if (meta.role === "owner" && (meta.backend || meta.backendData) && backends.enabled) {
      try {
        snap = versionSnapshot((await api.backendData(id)).snapshots, from);
      } catch {
        // No snapshots to offer: the code can still be restored.
      }
    }
    if (snap) {
      busy = false;
      withData = false;
      restoreAsk = { from, snap };
      return;
    }
    try {
      await restoreVersion(from);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  async function restoreVersion(from: number) {
    const r = await api.restoreVersion(id, from);
    viewing = null;
    load();
    return r.version;
  }

  // The dialog's step: the version, then its data if asked. The version stays
  // restored when the data can't be: that is said apart, not as the dialog's
  // error, which would read as if nothing had happened.
  async function restoreWithData() {
    const a = restoreAsk;
    if (!a) return;
    const v = await restoreVersion(a.from);
    if (!withData) return;
    try {
      await api.restoreSnapshot(id, a.snap.id);
      reloads++;
    } catch (e) {
      dataFailed = t("viewer.dataNotRestored", { from: a.from, v, why: backendErrorMessage(e) });
    }
  }

  async function toggleFavorite() {
    if (!meta) return;
    starPop = false;
    requestAnimationFrame(() => (starPop = true));
    await toggleFav({ kind: "page", id, name: meta.name, get favorite() { return meta?.favorite; }, set favorite(v) { if (meta) meta.favorite = !!v; } });
  }

  const copyLink = () => copyItemLink({ kind: "page", id });

  // A phone: some of the header's buttons move into the menu.
  let narrow = $state(matchMedia("(max-width: 860px)").matches);
  $effect(() => {
    const mq = matchMedia("(max-width: 860px)");
    const on = () => (narrow = mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  });

  // Focus: the header steps aside, a small pill stays.
  let focus = $state(false);
  let starPop = $state(false);
  let menuBtn = $state<HTMLButtonElement>();
  let menuOpen = $state(false);

  // A thumbnail: when an owner or editor opens the current version online
  // and it has none of its own yet (or asked for a new one).
  let wantThumb = $state(false);
  let capturing = false;
  async function framed(frame: HTMLIFrameElement) {
    const m = meta;
    if (!m || capturing || readOffline || shown !== m.version || !canEdit) return;
    if (!wantThumb && (m.thumbVersion ?? 0) >= m.version) return;
    capturing = true;
    try {
      const hash = await captureThumbnail(frame, id, m.version);
      if (hash && meta?.id === m.id) {
        meta.thumb = hash;
        meta.thumbVersion = m.version;
        changed();
        if (wantThumb) toast(t("viewer.thumbTaken"), { icon: "image" });
      } else if (wantThumb) {
        toast(t("viewer.thumbFailed"), { icon: "image", tone: "bad" });
      }
    } finally {
      capturing = false;
      wantThumb = false;
    }
  }
  function retakeThumb() {
    wantThumb = true;
    reloads++;
  }

  $effect(() => {
    if (meta && !readOffline && shown === meta.version) untrack(() => markSeen(id, meta!.version));
  });

  function back() {
    navigate(lastGalleryHref());
  }

  async function archive() {
    if (!meta) return;
    await archiveItem({ kind: "page", id, name: meta.name });
    navigate(lastGalleryHref());
  }

  onDestroy(() => (library.navOpen = false));

  const fmt = (s: string) => fmtDateTime(s);

  let menuItems = $derived.by((): MenuItem[] => {
    if (!meta) return [];
    const own = meta.role === "owner";
    const items: MenuItem[] = [];
    if (offline.supported && (!readOffline || kept?.pinned))
      items.push({
        label: saving ? t("viewer.saving") : t("viewer.keepOffline"),
        icon: "download",
        checked: !!kept?.pinned,
        disabled: saving || readOffline,
        run: togglePinned,
        attrs: { "data-keep-offline": "" },
      });
    if (meta.appUrl && !readOffline) items.push({ label: t("viewer.installApp"), icon: "app", href: meta.appUrl, external: true });
    if (canEdit && !readOffline) items.push({ label: t("viewer.appSettings"), icon: "sliders", run: () => (appOpen = true) });
    if (canEdit && !readOffline && offline.net.online) items.push({ label: t("viewer.retakeThumb"), icon: "image", run: retakeThumb });
    // On a phone the Share button is here.
    if (own && !readOffline && narrow) items.unshift({ label: t("menu.share"), icon: "people", run: () => (sharing = true) }, "separator");
    items.push("separator");
    items.push({ label: t("viewer.history"), icon: "history", kbd: "H", run: toggleHistory });
    if (hasPanel) items.push({ label: t("viewer.backend"), icon: "server", run: () => (panel = panel === "backend" ? null : "backend") });
    if (src) items.push({ label: t("viewer.openRaw"), icon: "external", href: src, external: true });
    items.push({ label: t("menu.copyLink"), icon: "link", run: copyLink });
    if (own && !readOffline && offline.net.online) {
      items.push("separator");
      items.push({ label: t("menu.archive"), icon: "archive", danger: true, run: archive });
    }
    return items;
  });

  function keys(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
    if ((e.target as HTMLElement).closest("input, textarea, select, [role=menu], [role=dialog], [contenteditable]")) return;
    const k = e.key.toLowerCase();
    if (e.code === "KeyF" || k === "f") {
      focus = !focus;
    } else if (e.code === "KeyS" || k === "s") {
      if (meta && !readOffline) toggleFavorite();
    } else if (e.code === "KeyH" || k === "h") {
      toggleHistory();
    } else if (e.key === "Escape") {
      if (focus) focus = false;
      else if (panel) panel = null;
      else if (viewing !== null) viewing = null;
      else back();
    }
  }
</script>

<svelte:window onkeydown={keys} />

<div class="viewer" class:focus>
  <div data-viewer-header class="vbar">
    <button class="icon-btn burger" aria-label={t("app.menu")} onclick={() => (library.navOpen = true)}><Icon name="menu" size={18} /></button>
    <a href={lastGalleryHref()} class="icon-btn" aria-label={t("viewer.back")} title={t("viewer.backHint")}><Icon name="back" size={18} stroke={2} /></a>
    <div class="vt">
      {#if meta?.owner}
        <small class="truncate">{t("share.from", { name: meta.owner })}</small>
      {:else}
        <small class="truncate"><a href={lastGalleryHref()}>{t("nav.mine")}</a></small>
      {/if}
      <strong class="truncate" dir="auto" title={meta?.name}>{meta?.name ?? "…"}</strong>
    </div>
    {#if meta && !readOffline}
      <button
        class="icon-btn star"
        class:on={meta.favorite}
        class:pop={starPop}
        aria-label={meta.favorite ? t("menu.unstar") : t("menu.star")}
        aria-pressed={meta.favorite}
        title={t("viewer.starHint")}
        onclick={toggleFavorite}><Icon name="star" size={16} filled={meta.favorite} /></button
      >
    {/if}
    {#if meta}
      <button
        class="vchip"
        aria-pressed={historyOpen}
        aria-label={t("viewer.historyLabel", { v: shown ?? meta.version })}
        title={t("viewer.historyHint")}
        onclick={toggleHistory}><span class="mono">v{shown}</span><Icon name="chevron-down" size={12} stroke={2.4} /></button
      >
    {/if}
    <span class="badges">
      {#if shownBundle}
        <span class="badge" title={t("viewer.bundleHint")}>bundle</span>
      {/if}
      {#if hasPanel}
        <button
          class="badge stat"
          class:ok={hasBackend}
          aria-pressed={panel === "backend"}
          title={t("viewer.backendHint")}
          onclick={() => (panel = panel === "backend" ? null : "backend")}><i></i>{t("viewer.backend")}</button
        >
      {:else if hasBackend}
        <span class="badge ok stat" title={t("viewer.backendHint")}><i></i>{t("viewer.backend")}</span>
      {/if}
      {#if missingSecrets.length && hasPanel}
        <button
          data-secrets-missing
          class="badge warn"
          title={meta?.role === "owner"
            ? t("viewer.secretsMissingOwner", { names: missingSecrets.join(", "), n: missingSecrets.length })
            : t("viewer.secretsMissingEditor", { names: missingSecrets.join(", "), n: missingSecrets.length })}
          aria-label={t("viewer.secretsMissing", { n: missingSecrets.length })}
          onclick={openSecrets}><Icon name="alert" size={12} stroke={2} />{t("viewer.secretsMissing", { n: missingSecrets.length })}</button
        >
      {/if}
      {#if readOffline}
        <span class="badge warn" title={t("viewer.offlineCopyHint")}>{t("viewer.offlineCopy")}</span>
      {/if}
      {#if meta && meta.role !== "owner"}
        <span class="badge">{meta.role === "editor" ? t("role.editor") : t("role.viewer")}</span>
      {/if}
    </span>
    <span class="sp"></span>
    {#if meta}
      <button class="icon-btn hide-s" aria-label={t("menu.copyLink")} title={t("menu.copyLink")} onclick={copyLink}><Icon name="link" /></button>
    {/if}
    {#if meta?.role === "owner" && !readOffline}
      <button class="btn sharebtn" onclick={() => (sharing = true)}>
        <ShareSummary people={meta.people} peopleNames={meta.peopleNames} isPublic={meta.public} linkViews={meta.linkViews} />
        <span>{t("gallery.share")}</span>
      </button>
    {/if}
    {#if meta}
      <button
        bind:this={menuBtn}
        class="icon-btn"
        aria-label={t("common.more")}
        aria-haspopup="menu"
        aria-expanded="false"
        onclick={() => (menuOpen = !menuOpen)}><Icon name="more" /></button
      >
      <button class="icon-btn hide-s" aria-label={t("viewer.focus")} title={t("viewer.focusHint")} onclick={() => (focus = true)}
        ><Icon name="expand" /></button
      >
    {/if}
  </div>

  {#if viewing !== null && meta}
    <div class="notice ac">
      <span>{t("viewer.viewingOld", { v: viewing, current: meta.version })}</span>
      <span class="sp"></span>
      {#if canEdit && !readOffline}
        <button disabled={busy} onclick={restore} class="btn primary">{t("viewer.restoreAs", { v: meta.version + 1 })}</button>
      {/if}
      <button class="btn" onclick={() => (viewing = null)}>{t("viewer.backToCurrent")}</button>
    </div>
  {/if}

  {#if superseded}
    <div data-superseded class="notice ac">
      <span>{t("viewer.newVersion")}</span>
      <button class="btn primary" onclick={reload}>{t("viewer.reload")}</button>
    </div>
  {/if}

  {#if dataFailed}
    <div data-restore-data-failed role="alert" class="notice bad">
      <span class="grow">{dataFailed}</span>
      <button class="icon-btn" aria-label={t("common.close")} onclick={() => (dataFailed = "")}><Icon name="close" /></button>
    </div>
  {/if}

  {#if meta?.backendPurgeAt && canEdit && !readOffline}
    <p data-purge-notice class="notice bad">
      {t("viewer.purgeNotice", { date: fmtDate(meta.backendPurgeAt, "long") })}
    </p>
  {/if}

  {#if hasBackend && !closed}
    {#if readOffline}
      <p data-backend-notice class="notice quiet">{t("viewer.backendOffline")}</p>
    {:else if backends.known && !backends.enabled}
      <p data-backend-notice class="notice quiet">{t("viewer.backendDisabled")}</p>
    {:else if backends.known && !backends.available}
      <p data-backend-notice class="notice quiet">{t("viewer.backendUnavailable")}</p>
    {/if}
  {/if}

  {#if error}
    <p class="err error">{error}</p>
  {:else}
    <div class="stage">
      {#if closed && meta}
        <div data-closed-version class="closed">
          <p>{t("viewer.closedVersion")}</p>
          <button class="link" onclick={() => (viewing = null)}>{t("viewer.openCurrent", { v: meta.version })}</button>
        </div>
      {:else if meta && shown}
        <PageFrame
          {id}
          {meta}
          version={shown}
          {readOffline}
          bundle={shownBundle}
          {reloads}
          onsuperseded={() => (superseded = true)}
          onload={framed}
        />
      {:else}
        <div class="loading"><span class="spin"></span></div>
      {/if}

      {#if historyOpen}
        <aside class="side-panel" aria-label={t("viewer.versionHistory")}>
          <div class="ph">
            <h2>{t("viewer.history")}</h2>
            <button class="icon-btn" aria-label={t("common.close")} onclick={() => (panel = null)}><Icon name="close" /></button>
          </div>
          <ul>
            {#each versions as v (v.version)}
              {@const current = v.version === meta?.version}
              <li>
                <button class="ver" class:on={v.version === shown} onclick={() => (viewing = current ? null : v.version)}>
                  <div class="vrow">
                    <span class="vnum">v{v.version}</span>
                    {#if current}<span class="badge ac">{t("viewer.current")}</span>{/if}
                    {#if v.bundle}<span class="badge">bundle</span>{/if}
                    {#if v.backend}<span class="badge ok">{t("viewer.backend")}</span>{/if}
                    {#if isClosed(v.version)}
                      <span class="badge" title={t("viewer.notViewableHint")}>{t("viewer.notViewable")}</span>
                    {/if}
                    {#if readOffline && kept?.versions.includes(v.version)}
                      <span class="badge" title={t("viewer.keptHint")}>{t("common.offline")}</span>
                    {/if}
                    {#if v.sizeBytes}<span class="size mono">{fmtBytes(v.sizeBytes)}</span>{/if}
                  </div>
                  {#if v.note}<div class="note" dir="auto">{v.note}</div>{/if}
                  {#if v.createdAt}<div class="meta mono" title={fmt(v.createdAt)}>{fmtRelative(v.createdAt)}</div>{/if}
                  <div class="meta truncate">
                    {v.editedBy ?? ""}{#if v.restoredFrom} · {t("viewer.restoredFrom", { v: v.restoredFrom })}{/if}
                  </div>
                </button>
              </li>
            {/each}
          </ul>
        </aside>
      {/if}
      {#if panel === "backend" && hasPanel && meta}
        <BackendPanel
          page={meta}
          bind:tab={backendTab}
          onclose={() => (panel = null)}
          ondatachange={() => reloads++}
          onsecretsmissing={setMissing}
        />
      {/if}
    </div>
  {/if}

  <div class="pill" aria-hidden={!focus}>
    <span class="truncate" dir="auto">{meta?.name}</span>
    {#if meta}<span class="mono dim">v{shown}</span>{/if}
    <button class="icon-btn" tabindex={focus ? 0 : -1} aria-label={t("viewer.unfocus")} onclick={() => (focus = false)}
      ><Icon name="collapse" size={14} stroke={2} /></button
    >
  </div>
</div>

{#if menuOpen && menuBtn}
  <Menu anchor={menuBtn} items={menuItems} label={t("common.more")} onclose={() => (menuOpen = false)} />
{/if}

{#if restoreAsk && meta}
  {@const a = restoreAsk}
  <ConfirmDialog
    title={t("viewer.restoreTitle", { v: a.from })}
    confirmLabel={t("viewer.restoreAs", { v: meta.version + 1 })}
    run={restoreWithData}
    onclose={() => (restoreAsk = null)}
  >
    <p>{t("viewer.restoreBody", { from: a.from, v: meta.version + 1 })}</p>
    <label class="check">
      <input type="checkbox" bind:checked={withData} data-restore-data />
      <span>{t("viewer.restoreWithData", { v: a.from, when: fmt(a.snap.createdAt) })}</span>
    </label>
    {#if withData}
      <p class="muted">{t("viewer.restoreDataWarning")}</p>
    {:else}
      <p class="muted">{t("viewer.restoreDataKept")}</p>
    {/if}
  </ConfirmDialog>
{/if}

{#if appOpen}
  <AppSettings {id} onclose={() => (appOpen = false)} />
{/if}

{#if sharing && meta}
  <ShareDialog
    kind="page"
    {id}
    name={meta.name}
    version={meta.version}
    onclose={(c) => {
      sharing = false;
      if (c) {
        load();
        changed();
      }
    }}
  />
{/if}

<style>
  .viewer {
    display: flex;
    flex-direction: column;
    block-size: 100dvh;
    position: relative;
  }
  .vbar {
    display: flex;
    align-items: center;
    gap: 6px;
    min-block-size: 52px;
    padding-inline: 8px 10px;
    border-block-end: 1px solid var(--line);
    flex: none;
    transition:
      margin-block-start 0.35s var(--ease),
      opacity 0.25s;
  }
  .focus .vbar {
    margin-block-start: -53px;
    opacity: 0;
    pointer-events: none;
  }
  .burger {
    display: none;
  }
  .vt {
    display: flex;
    flex-direction: column;
    min-inline-size: 0;
    line-height: 1.2;
    padding-inline-start: 2px;
  }
  .vt small {
    font-size: var(--fs-xs);
    color: var(--mu-2);
  }
  .vt small a:hover {
    color: var(--tx);
    text-decoration: underline;
  }
  .vt strong {
    font-weight: 600;
    font-size: var(--fs);
  }
  .star.on {
    color: var(--ac);
  }
  .star.pop :global(svg) {
    animation: pop 0.45s var(--spring);
  }
  .vchip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    block-size: 24px;
    padding-inline: 8px;
    border-radius: 6px;
    border: 1px solid var(--line-2);
    color: var(--mu);
    flex: none;
  }
  .vchip:hover,
  .vchip[aria-pressed="true"] {
    color: var(--tx);
    border-color: var(--ctl);
  }
  .badges {
    display: flex;
    align-items: center;
    gap: 6px;
    min-inline-size: 0;
    overflow: hidden;
  }
  .stat i {
    inline-size: 6px;
    block-size: 6px;
    border-radius: 50%;
    background: currentcolor;
  }
  button.badge {
    cursor: pointer;
  }
  button.badge[aria-pressed="true"] {
    box-shadow: inset 0 0 0 1px currentcolor;
  }
  .sp {
    flex: 1;
  }
  .sharebtn {
    gap: 8px;
  }
  .stage {
    position: relative;
    display: flex;
    flex: 1;
    min-block-size: 0;
    /* A side panel sliding in must not scroll the page sideways. */
    overflow: hidden;
  }
  .closed {
    flex: 1;
    padding: 20px;
    color: var(--mu);
    display: grid;
    align-content: start;
    gap: 8px;
  }
  .loading {
    flex: 1;
    display: grid;
    place-items: center;
  }
  .err {
    padding: 20px;
  }
  .grow {
    flex: 1;
    overflow-wrap: anywhere;
  }
  .side-panel {
    inline-size: 300px;
    max-inline-size: 100%;
    border-inline-start: 1px solid var(--line);
    background: var(--bg);
    overflow-y: auto;
    flex: none;
    animation: panel-in 0.28s var(--ease);
  }
  .ph {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-block: 12px 6px;
    padding-inline: 16px 8px;
  }
  .ph h2 {
    font-size: var(--fs-sm);
    font-weight: 600;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .ver {
    inline-size: 100%;
    padding-block: 8px;
    padding-inline: 16px;
    display: grid;
    gap: 2px;
    font-size: var(--fs-sm);
  }
  .ver:hover {
    background: var(--raise);
  }
  .ver.on {
    background: var(--raise-2);
  }
  .vrow {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .vnum {
    font-weight: 600;
  }
  .size {
    margin-inline-start: auto;
    color: var(--mu-2);
  }
  .note {
    overflow-wrap: anywhere;
  }
  .meta {
    color: var(--mu-2);
    font-size: var(--fs-xs);
  }
  .pill {
    position: fixed;
    inset-block-start: 12px;
    inset-inline: 0;
    margin-inline: auto;
    inline-size: fit-content;
    max-inline-size: calc(100% - 24px);
    z-index: 40;
    display: flex;
    align-items: center;
    gap: 8px;
    padding-block: 4px;
    padding-inline: 12px 4px;
    border-radius: 99px;
    background: var(--glass);
    backdrop-filter: blur(10px);
    border: 1px solid var(--line-2);
    box-shadow: var(--shadow);
    font-size: var(--fs-sm);
    transform: translateY(-80px);
    transition: transform 0.45s var(--spring);
  }
  .focus .pill {
    transform: none;
  }
  .pill .icon-btn {
    inline-size: 26px;
    block-size: 26px;
    border-radius: 99px;
  }
  @keyframes panel-in {
    from {
      opacity: 0;
      transform: translateX(12px);
    }
  }
  @keyframes pop {
    35% {
      transform: scale(0.5) rotate(-15deg);
    }
    70% {
      transform: scale(1.25);
    }
  }
  @media (max-width: 860px) {
    .burger {
      display: inline-grid;
    }
    .vbar {
      padding-inline: 4px 6px;
      gap: 2px;
    }
    .hide-s,
    .sharebtn,
    .badges > :not(.warn) {
      display: none;
    }
    .side-panel {
      position: absolute;
      inset-block: 0;
      inset-inline-end: 0;
      z-index: 10;
      inline-size: min(320px, 100%);
      box-shadow: var(--shadow);
    }
  }
</style>
