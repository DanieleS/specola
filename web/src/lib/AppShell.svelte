<script lang="ts">
  // A page installed as an app (docs/page-apps.md): the page alone, full
  // screen, at /app/{id}/. The server gave this document the app's head
  // (manifest, name, colors, icon); here the page is shown as in the viewer,
  // kept for offline, and pinned once the app is installed.
  import { untrack } from "svelte";
  import { api, HttpError, Unauthorized, UNAUTHORIZED_EVENT, type PageMeta } from "./api";
  import { refreshBackends } from "./backends.svelte";
  import { t } from "./i18n.svelte";
  import InstallBanner from "./InstallBanner.svelte";
  import { install, standalone } from "./install.svelte";
  import * as offline from "./offline.svelte";
  import PageFrame from "./PageFrame.svelte";
  import { startSession } from "./session";

  let { id }: { id: string } = $props();

  let ready = $state(false);
  let meta = $state<PageMeta | null>(null);
  let error = $state("");
  let gone = $state(false);
  let superseded = $state(false);
  let reloads = $state(0);

  let kept = $derived(offline.index.pages[id]);
  let readOffline = $derived(!!meta && (meta.offline || !offline.net.online));
  // Offline, the current version if kept, else the latest kept.
  let shown = $derived(
    readOffline && kept && meta && !kept.versions.includes(meta.version) ? kept.versions.at(-1) : meta?.version,
  );
  // Installed: the page is saved for offline, never evicted.
  let pinned = $derived(standalone() || install.installed);

  // Signed out: sign in and come back here.
  function signIn() {
    location.href = "/auth/login?next=" + encodeURIComponent(location.pathname);
  }
  addEventListener(UNAUTHORIZED_EVENT, signIn);

  startSession()
    .then(() => {
      ready = true;
      load();
    })
    .catch((e) => {
      if (e instanceof Unauthorized) return signIn();
      error = String(e);
    });

  async function load() {
    try {
      meta = await api.pageMeta(id);
    } catch (e) {
      if (e instanceof Unauthorized) return;
      if (e instanceof HttpError && (e.status === 404 || e.status === 403)) {
        // Gone, or no longer shared: what this device keeps goes too.
        gone = true;
        await offline.remove(id).catch(() => {});
        return;
      }
      const k = offline.index.pages[id];
      if (k) meta = offline.keptMeta(k);
      else error = e instanceof Error ? e.message : String(e);
    }
  }

  $effect(() => {
    if (meta?.backend && !readOffline) untrack(() => void refreshBackends());
  });

  // Online, keep what is shown for offline; pinned once installed.
  $effect(() => {
    const m = meta;
    const v = shown;
    const pin = pinned;
    if (!m || !v || readOffline) return;
    untrack(() => offline.keep(m, v, pin)).catch((e) => console.warn("keep offline:", e));
  });

  // The current version again, in a new frame.
  async function reload() {
    superseded = false;
    const before = shown;
    try {
      meta = await api.pageMeta(id);
      if (meta.version === before) reloads++;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }
</script>

<div class="app">
  {#if gone}
    <div data-app-gone class="msg">
      <p>{t("appShell.gone")}</p>
      <a href="/" class="link">{t("appShell.openSpecola")}</a>
    </div>
  {:else if error}
    <div class="msg">
      <p class="error">{error}</p>
      <button class="link" onclick={() => location.reload()}>{t("common.retry")}</button>
    </div>
  {:else if ready && meta && shown}
    <div class="frame">
      <PageFrame
        {id}
        {meta}
        version={shown}
        {readOffline}
        bundle={offline.isBundle(id, shown) || (shown === meta.version && !!meta.bundle)}
        {reloads}
        onsuperseded={() => (superseded = true)}
      />
    </div>
    <InstallBanner name={meta.name} key={id} />
  {/if}

  {#if superseded}
    <div data-superseded role="status" class="toast">
      <span>{t("viewer.newVersion")}</span>
      <button class="btn primary" onclick={reload}>{t("viewer.reload")}</button>
    </div>
  {/if}
</div>

<style>
  .app {
    position: fixed;
    inset: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg);
  }
  .frame {
    display: flex;
    flex: 1;
    min-block-size: 0;
  }
  .msg {
    margin: auto;
    max-inline-size: 24rem;
    padding: 24px;
    text-align: center;
    display: grid;
    gap: 14px;
    justify-items: center;
    overflow-wrap: anywhere;
  }
  .toast {
    position: fixed;
    inset-block-start: 12px;
    inset-inline: 0;
    margin-inline: auto;
    inline-size: fit-content;
    max-inline-size: calc(100% - 24px);
    z-index: 20;
    display: flex;
    align-items: center;
    gap: 12px;
    padding-block: 6px;
    padding-inline: 12px 6px;
    border-radius: 10px;
    background: var(--glass);
    backdrop-filter: blur(10px);
    border: 1px solid var(--line-2);
    box-shadow: var(--shadow);
    font-size: var(--fs-sm);
  }
</style>
