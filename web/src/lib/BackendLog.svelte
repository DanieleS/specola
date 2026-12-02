<script lang="ts">
  import { tick } from "svelte";
  import { api, type BackendLogLine } from "./api";
  import { backendErrorMessage } from "./errors";
  import { i18n, t } from "./i18n.svelte";

  // The backend log of a page (docs/page-backends.md, "Observability"), for
  // its owners and editors: what the runner keeps of its console output,
  // uncaught errors and crashes, polled while it is shown (the Log tab of
  // the Backend panel). focus asks to show the lines of an error's ref
  // (from the Jobs tab); n changes on every ask, so asking again for the
  // same ref scrolls to it again.
  let { id, focus = null }: { id: string; focus?: { ref: string; n: number } | null } = $props();

  const EVERY = 3000;
  const MAX = 1000; // as many as the runner keeps

  let lines = $state<BackendLogLine[]>([]);
  let error = $state("");
  let list = $state<HTMLElement>();
  // The ref asked for wasn't among the lines the runner still keeps.
  let notFound = $state("");
  // The first poll has answered: until then, no line is not "not found".
  let polled = $state(false);

  $effect(() => {
    const page = id;
    let since = 0;
    let live = true;
    let timer = 0;
    lines = [];
    error = "";
    polled = false;
    async function poll() {
      // A hidden tab doesn't need the lines; they are kept until it's back.
      if (!document.hidden) {
        try {
          const r = await api.backendLogs(page, since);
          if (!live) return;
          error = "";
          polled = true;
          const fresh = (r.lines ?? []).filter((l) => l.seq > since);
          if (fresh.length) {
            // Follow the end only for a reader who is there already.
            const atEnd = !list || list.scrollHeight - list.scrollTop - list.clientHeight < 24;
            lines = [...lines, ...fresh].slice(-MAX);
            since = fresh[fresh.length - 1].seq;
            if (atEnd) {
              await tick();
              list?.scrollTo({ top: list.scrollHeight });
            }
          }
        } catch (e) {
          if (!live) return;
          error = backendErrorMessage(e);
        }
      }
      if (live) timer = window.setTimeout(poll, EVERY);
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  });

  // Scrolls to the first line of the ref asked for once lines are there
  // (the first poll may still be on its way when the tab opens).
  // Once per ask: later polls must not pull the reader back there.
  let shownFocus = -1;
  $effect(() => {
    const f = focus;
    if (!f || f.n === shownFocus) return;
    const has = lines.some((l) => l.ref === f.ref);
    if (!has) {
      notFound = polled ? f.ref : "";
      return;
    }
    notFound = "";
    shownFocus = f.n;
    void tick().then(() => {
      const el = list?.querySelector(`[data-ref="${CSS.escape(f.ref)}"]`);
      el?.scrollIntoView({ block: "center" });
    });
  });

  const time = (s: string) => {
    const d = new Date(s);
    return isNaN(d.getTime()) ? s : d.toLocaleTimeString(i18n.locale.length > 3 ? "en" : i18n.locale, { hour12: false });
  };
</script>

<div data-backend-log class="log">
  <div class="top">
    <p class="dim small">{t("blog.intro")}</p>
    <button class="btn small quiet" disabled={!lines.length} onclick={() => (lines = [])}>{t("blog.clear")}</button>
  </div>
  {#if error}
    <p class="pad error">{error}</p>
  {/if}
  {#if notFound}
    <p class="pad muted small" role="status">{t("blog.refGone", { ref: notFound })}</p>
  {/if}
  <ol bind:this={list} class="lines" dir="ltr">
    {#each lines as l (l.seq)}
      <li class:hit={focus && l.ref === focus.ref} data-level={l.level} data-ref={l.ref}>
        <span class="dim">{time(l.time)}</span>
        <span class="lv {l.level}">{l.level}</span>
        {#if l.ref}<span class="dim" title={t("blog.refHint")}>ref {l.ref}</span>{/if}
        <div class="txt">{l.text}</div>
      </li>
    {:else}
      {#if !error}
        <li class="none">{t("blog.empty")}</li>
      {/if}
    {/each}
  </ol>
</div>

<style>
  .log {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-block-size: 0;
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-block: 0 8px;
    padding-inline: 16px;
  }
  .small {
    font-size: var(--fs-xs);
  }
  .pad {
    padding-block: 0 8px;
    padding-inline: 16px;
    overflow-wrap: anywhere;
    font-size: var(--fs-sm);
  }
  .lines {
    flex: 1;
    min-block-size: 0;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding-block: 0 16px;
    padding-inline: 16px;
    font-family: var(--font-mono);
    font-size: 12px;
    line-height: 1.6;
  }
  li {
    padding-block: 2px;
    border-block-end: 1px solid var(--line);
  }
  li.hit {
    background: var(--warn-a);
  }
  .lv {
    text-transform: uppercase;
    color: var(--mu-2);
  }
  .lv.error {
    color: var(--bad);
  }
  .lv.warn {
    color: var(--warn);
  }
  .lv.info {
    color: var(--ac);
  }
  .txt {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--tx);
  }
  .none {
    padding-block: 8px;
    font-family: var(--font);
    font-size: var(--fs-sm);
    color: var(--mu-2);
    border: 0;
  }
</style>
