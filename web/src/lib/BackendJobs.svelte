<script lang="ts" module>
  // A plain-words reading of the common five-field schedules (UTC), shown
  // next to the schedule itself; "" for the others, which are shown as they
  // are. Only what is sure is said: anything unusual gets no hint rather
  // than a wrong one. In the app's language.
  import { fmtList, i18n, t } from "./i18n.svelte";

  const DAY_NAMES = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];
  const MONTH_NAMES = ["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"];
  const lang = () => (i18n.locale.includes("-X") ? "en" : i18n.locale);
  // 2026-11-01 is a Sunday.
  const dayName = (d: number) => new Intl.DateTimeFormat(lang(), { weekday: "long", timeZone: "UTC" }).format(Date.UTC(2026, 10, 1 + d));
  const monthName = (m: number) => new Intl.DateTimeFormat(lang(), { month: "long", timeZone: "UTC" }).format(Date.UTC(2026, m - 1, 1));

  // A single value of a field: a number, or a name where the field has them.
  function num(v: string, min: number, max: number, names?: string[]): number | null {
    const i = names?.indexOf(v.toLowerCase()) ?? -1;
    if (i >= 0) return min + i;
    if (!/^\d{1,2}$/.test(v)) return null;
    const n = Number(v);
    return n >= min && n <= max ? n : null;
  }

  // A list of single values (no ranges or steps), or null.
  function nums(f: string, min: number, max: number, names?: string[]): number[] | null {
    const out: number[] = [];
    for (const p of f.split(",")) {
      const n = num(p, min, max, names);
      if (n === null) return null;
      out.push(n);
    }
    return out;
  }

  const two = (n: number) => String(n).padStart(2, "0");

  // The days of week of a dow field, as words: "Monday", "weekdays",
  // "Monday and Friday", "Monday to Wednesday"; null when it can't say.
  function days(f: string): { kind: "every" | "weekdays" | "weekends" | "list"; text: string } | null {
    const range = /^(\w+)-(\w+)$/.exec(f);
    if (range) {
      const a = num(range[1], 0, 7, DAY_NAMES);
      const b = num(range[2], 0, 7, DAY_NAMES);
      if (a === null || b === null || a > b) return null;
      if (a === 1 && b === 5) return { kind: "weekdays", text: "" };
      if (a === 0 && b === 6) return { kind: "every", text: "" };
      return { kind: "list", text: t("jobs.dayRange", { from: dayName(a % 7), to: dayName(b % 7) }) };
    }
    const list = nums(f, 0, 7, DAY_NAMES);
    if (!list) return null;
    const set = [...new Set(list.map((d) => d % 7))].sort();
    if (set.join() === "0,6") return { kind: "weekends", text: "" };
    return { kind: "list", text: fmtList(set.map(dayName)) };
  }

  export function describeSchedule(schedule: string): string {
    const f = schedule.trim().split(/\s+/);
    if (f.length !== 5) return "";
    const [mi, h, dom, mon, dow] = f;
    const minute = num(mi, 0, 59);

    // Below the hour: every minute, every N minutes.
    if (h === "*" && dom === "*" && mon === "*" && dow === "*") {
      if (mi === "*") return t("jobs.everyMinute");
      const step = /^\*\/(\d+)$/.exec(mi);
      // */7 restarts at each hour (…, :49, :56, :00): "every 7 minutes" only for a divisor of 60.
      if (step) {
        const n = Number(step[1]);
        return n === 1 ? t("jobs.everyMinute") : 60 % n === 0 ? t("jobs.everyNMinutes", { n }) : "";
      }
      if (minute !== null) return minute === 0 ? t("jobs.everyHourOnTheHour") : t("jobs.everyHourAt", { m: two(minute) });
      return "";
    }
    if (minute === null) return "";

    // Every N hours, at a minute.
    const hourStep = /^\*\/(\d+)$/.exec(h);
    if (hourStep && dom === "*" && mon === "*" && dow === "*") {
      const n = Number(hourStep[1]);
      if (24 % n !== 0) return ""; // as for minutes: it restarts at midnight
      return n === 1 ? t("jobs.everyHourAt", { m: two(minute) }) : t("jobs.everyNHoursAt", { n, m: two(minute) });
    }

    // At given times of day.
    const hours = nums(h, 0, 23);
    if (!hours) return "";
    const times = fmtList(hours.map((x) => `${two(x)}:${two(minute)}`));

    if (mon === "*" && dom === "*") {
      if (dow === "*") return t("jobs.everyDayAt", { times });
      const d = days(dow);
      if (!d) return "";
      if (d.kind === "every") return t("jobs.everyDayAt", { times });
      if (d.kind === "weekdays") return t("jobs.weekdaysAt", { times });
      if (d.kind === "weekends") return t("jobs.weekendsAt", { times });
      return t("jobs.daysAt", { days: d.text, times });
    }
    if (dow !== "*") return ""; // day of month OR day of week: too subtle for a hint
    const doms = nums(dom, 1, 31);
    if (!doms) return "";
    const list = fmtList(doms.map(String));
    if (mon === "*") return t("jobs.monthlyAt", { days: list, times });
    const months = nums(mon, 1, 12, MONTH_NAMES);
    if (!months) return "";
    return t("jobs.yearlyAt", { months: fmtList(months.map(monthName)), days: list, times });
  }
</script>

<script lang="ts">
  import { secretsApi, type CronJob } from "./api";
  import { backendErrorMessage } from "./errors";
  import { fmtDateTime, fmtRelative } from "./i18n.svelte";

  // A page's scheduled jobs (docs/page-backends.md, "Scheduled jobs"), the
  // Jobs tab of the Backend panel, for its owners and editors: what the
  // current version declares, when each runs next and how it last ended.
  // A failed run names a ref; onref shows its lines in the Log tab.
  let { id, onref }: { id: string; onref?: (ref: string) => void } = $props();

  // Jobs run at most once a minute and the ticker every 30 s: more often
  // would show nothing new.
  const EVERY = 30_000;

  let jobs = $state<CronJob[] | null>(null);
  let error = $state("");
  let loading = $state(false);
  // Re-renders the relative times ("in 3 min") without asking the server.
  let now = $state(Date.now());

  async function load(page: string) {
    loading = true;
    try {
      const r = await secretsApi.cron(page);
      if (page !== id) return;
      jobs = r.jobs ?? [];
      error = "";
    } catch (e) {
      if (page === id) error = backendErrorMessage(e);
    } finally {
      loading = false;
      now = Date.now();
    }
  }

  $effect(() => {
    const page = id;
    jobs = null;
    error = "";
    void load(page);
    const poll = window.setInterval(() => !document.hidden && void load(page), EVERY);
    const clock = window.setInterval(() => (now = Date.now()), 10_000);
    return () => {
      clearInterval(poll);
      clearInterval(clock);
    };
  });

  // The ref of a failed run, which the log names its lines by
  // ("message (ref r…)", or the ref alone).
  function refOf(err: string | undefined): string {
    if (!err) return "";
    const m = /\(ref ([^\s()]+)\)\s*$/.exec(err) ?? /^ref ([^\s()]+)$/.exec(err.trim());
    return m ? m[1] : "";
  }
  // The message without its ref, which is shown as a link.
  const messageOf = (err: string) => err.replace(/\s*\(ref [^\s()]+\)\s*$/, "").replace(/^ref [^\s()]+$/, "");

  const statusLabel = (s: string) =>
    ({
      ok: t("jobs.statusOk"),
      error: t("jobs.statusError"),
      timeout: t("jobs.statusTimeout"),
      "no-handler": t("jobs.statusNoHandler"),
      unavailable: t("jobs.statusUnavailable"),
      skipped: t("jobs.statusSkipped"),
    })[s] ?? s;
  const statusClass = (s: string) =>
    s === "ok" ? "ok" : s === "error" || s === "timeout" ? "bad" : s === "no-handler" ? "warn" : "";
  const statusTitle = (s: string) =>
    ({
      "no-handler": t("jobs.titleNoHandler"),
      unavailable: t("jobs.titleUnavailable"),
      skipped: t("jobs.titleSkipped"),
      timeout: t("jobs.titleTimeout"),
    })[s] ?? "";

  // "in 3 minutes", "2 hours ago": next to the full date, which is in the title.
  const relative = (s: string, at: number) => (isNaN(new Date(s).getTime()) ? s : fmtRelative(s, at));
  const fmt = (s: string) => fmtDateTime(s);
  const duration = (ms: number) => (ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(ms < 10_000 ? 1 : 0)} s`);
</script>

<div data-backend-jobs class="pane">
  <div class="top">
    <p class="dim small">{t("jobs.intro")}</p>
    <button class="btn small quiet" disabled={loading} onclick={() => load(id)}>{t("jobs.refresh")}</button>
  </div>

  {#if error}<p class="error wrap" role="alert">{error}</p>{/if}

  {#if jobs}
    <ul>
      {#each jobs as j (j.name)}
        {@const hint = describeSchedule(j.schedule)}
        {@const ref = refOf(j.lastError)}
        <li data-job={j.name} data-status={j.lastStatus ?? ""}>
          <div class="tags">
            <span class="name">{j.name}</span>
            {#if j.lastStatus}
              <span class="badge {statusClass(j.lastStatus)}" title={statusTitle(j.lastStatus)} data-job-status>{statusLabel(j.lastStatus)}</span>
            {:else}
              <span class="badge" data-job-status>{t("jobs.notRunYet")}</span>
            {/if}
          </div>
          <div class="sched small">
            <code dir="ltr">{j.schedule}</code>{#if hint}<span class="dim" data-schedule-hint>{` · ${hint} (UTC)`}</span>{/if}
          </div>
          <dl class="small">
            <dt>{t("jobs.next")}</dt>
            <dd>
              {#if j.nextRunAt}
                <span title={fmt(j.nextRunAt)}>{relative(j.nextRunAt, now)}</span>
                <span class="dim">· {fmt(j.nextRunAt)}</span>
              {:else}
                <span>{t("jobs.notScheduled")}</span>
              {/if}
            </dd>
            <dt>{t("jobs.last")}</dt>
            <dd>
              {#if j.lastRunAt}
                <span title={fmt(j.lastRunAt)}>{relative(j.lastRunAt, now)}</span>
                {#if j.lastDurationMs != null}<span class="dim">· {t("jobs.took", { d: duration(j.lastDurationMs) })}</span>{/if}
              {:else}
                <span>{t("jobs.never")}</span>
              {/if}
            </dd>
          </dl>
          {#if j.lastError}
            {@const msg = messageOf(j.lastError)}
            <p class="err small wrap" data-job-error>
              {#if msg}{msg}{/if}
              {#if ref}
                {#if onref}
                  <button class="link" title={t("jobs.showRef")} onclick={() => onref?.(ref)}>ref {ref}</button>
                {:else}
                  <span class="dim">ref {ref}</span>
                {/if}
              {/if}
            </p>
          {/if}
        </li>
      {:else}
        <li class="dim">{t("jobs.none")}</li>
      {/each}
    </ul>
  {:else if loading}
    <p class="dim">{t("common.loading")}</p>
  {/if}
</div>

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
  .top {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }
  .small {
    font-size: var(--fs-xs);
  }
  .wrap {
    overflow-wrap: anywhere;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border-block: 1px solid var(--line);
  }
  li {
    padding-block: 10px;
    display: grid;
    gap: 4px;
  }
  li + li {
    border-block-start: 1px solid var(--line);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
  }
  .name {
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .sched {
    color: var(--mu);
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 2px 12px;
    margin: 0;
    color: var(--mu);
  }
  dd {
    margin: 0;
    color: var(--tx);
  }
  .err {
    color: var(--bad);
  }
</style>
