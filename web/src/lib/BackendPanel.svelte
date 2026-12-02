<script lang="ts" module>
  export type BackendTab = "log" | "data" | "secrets" | "jobs";
</script>

<script lang="ts">
  import type { PageMeta } from "./api";
  import BackendData from "./BackendData.svelte";
  import BackendJobs from "./BackendJobs.svelte";
  import BackendLog from "./BackendLog.svelte";
  import BackendSecrets from "./BackendSecrets.svelte";
  import { t } from "./i18n.svelte";
  import Icon from "./ui/Icon.svelte";

  // The viewer's "Backend" panel (docs/page-backends.md): the log, the
  // secrets and the scheduled jobs, for owners and editors of a page whose
  // current version has a backend, and its data, for anyone (what each can
  // do there depends on their role). A page that went static keeps its data,
  // so it has the Data tab alone. tab: the one shown, which the viewer sets
  // to open the panel on Secrets from its "missing secrets" notice.
  let {
    page,
    tab: chosen = $bindable("log"),
    onclose,
    ondatachange,
    onsecretsmissing,
  }: {
    page: PageMeta;
    tab?: BackendTab;
    onclose: () => void;
    ondatachange: () => void;
    /** The declared secrets without a value, each time the Secrets tab loads them. */
    onsecretsmissing?: (names: string[]) => void;
  } = $props();

  let full = $derived(!!page.backend && (page.role === "owner" || page.role === "editor"));
  let tab = $derived(full ? chosen : "data");
  // A ref the Jobs tab asked the log to show; n tells asks apart.
  let focus = $state<{ ref: string; n: number } | null>(null);

  function showRef(ref: string) {
    focus = { ref, n: (focus?.n ?? 0) + 1 };
    chosen = "log";
  }

  // Chosen by hand: the log opens where its reader left it, not at a ref.
  function pick(t: BackendTab) {
    focus = null;
    chosen = t;
  }

  let tabs = $derived<{ id: BackendTab; label: string }[]>([
    { id: "log", label: t("bpanel.log") },
    { id: "data", label: t("bpanel.data") },
    { id: "secrets", label: t("bpanel.secrets") },
    { id: "jobs", label: t("bpanel.jobs") },
  ]);
</script>

<!-- Beside the page on a wide screen; over it, full width, on a phone. -->
<aside data-backend-panel class="panel" aria-label={t("viewer.backend")}>
  <div class="ph">
    <h2>{t("viewer.backend")}</h2>
    {#if full}
      <!-- Four tabs fit a phone; if a narrow one can't, they scroll rather than push the close button out. -->
      <div class="tabs" role="tablist" aria-label={t("viewer.backend")}>
        {#each tabs as tb (tb.id)}
          <button role="tab" aria-selected={tab === tb.id} onclick={() => pick(tb.id)}>{tb.label}</button>
        {/each}
      </div>
    {/if}
    <button class="icon-btn close" aria-label={t("bpanel.close")} onclick={onclose}><Icon name="close" /></button>
  </div>
  {#if tab === "log"}
    <BackendLog id={page.id} {focus} />
  {:else if tab === "secrets"}
    <BackendSecrets {page} onmissing={onsecretsmissing} />
  {:else if tab === "jobs"}
    <BackendJobs id={page.id} onref={showRef} />
  {:else}
    <BackendData {page} {ondatachange} />
  {/if}
</aside>

<style>
  .panel {
    display: flex;
    flex-direction: column;
    inline-size: 28rem;
    max-inline-size: 100%;
    flex: none;
    border-inline-start: 1px solid var(--line);
    background: var(--bg);
    animation: panel-in 0.28s var(--ease);
  }
  .ph {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-block: 12px 10px;
    padding-inline: 16px 8px;
  }
  h2 {
    font-size: var(--fs-sm);
    font-weight: 600;
    flex: none;
  }
  .tabs {
    flex: 1;
    min-inline-size: 0;
    justify-content: flex-end;
  }
  .close {
    flex: none;
  }
  @keyframes panel-in {
    from {
      opacity: 0;
      transform: translateX(12px);
    }
  }
  @media (max-width: 860px) {
    .panel {
      position: absolute;
      inset-block: 0;
      inset-inline-end: 0;
      z-index: 10;
      inline-size: 100%;
      box-shadow: var(--shadow);
    }
  }
</style>
