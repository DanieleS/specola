<script lang="ts">
  // A page's public links: who each is for, which version it shows, how
  // often it is opened, until when; and a new one, whose address is shown
  // (and copied) once, since Specola keeps only its hash.
  import { api, type PublicLink } from "./api";
  import { fmtBytes, fmtDate, fmtNumber, fmtRelative, t } from "./i18n.svelte";
  import Icon from "./ui/Icon.svelte";
  import { toast } from "./ui/toast.svelte";

  let {
    id,
    version,
    links = $bindable([]),
    onchange,
  }: { id: string; version?: number; links?: PublicLink[]; onchange: () => void } = $props();

  let loading = $state(true);
  let creating = $state(false);
  let label = $state("");
  let days = $state("30");
  let pin = $state(false);
  let busy = $state(false);
  let error = $state("");
  // The address of the link just made: the server keeps only its hash.
  let fresh = $state<{ id: string; url: string } | null>(null);
  // A revoke waiting for its second click.
  let revoking = $state<string | null>(null);

  async function load() {
    try {
      links = await api.publicLinks(id);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }
  load();

  async function run(fn: () => Promise<void>) {
    busy = true;
    error = "";
    try {
      await fn();
      onchange();
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function create(e: Event) {
    e.preventDefault();
    run(async () => {
      const l = await api.createPublicLink(id, {
        label: label.trim(),
        version: pin && version ? version : undefined,
        expiresInDays: Number(days) || undefined,
      });
      fresh = { id: l.id, url: l.url };
      label = "";
      creating = false;
      await copy();
    });
  }

  async function copy() {
    if (!fresh) return;
    try {
      await navigator.clipboard.writeText(fresh.url);
      toast(t("links.copied"), { icon: "link" });
    } catch {
      // The field below shows it to copy by hand.
    }
  }

  function revoke(l: PublicLink) {
    if (revoking !== l.id) {
      revoking = l.id;
      setTimeout(() => revoking === l.id && (revoking = null), 4000);
      return;
    }
    revoking = null;
    run(async () => {
      await api.revokePublicLink(id, l.id);
      if (fresh?.id === l.id) fresh = null;
      toast(t("links.revoked"), { icon: "trash" });
    });
  }

  function details(l: PublicLink) {
    const parts = [l.version ? t("links.pinned", { v: l.version }) : t("links.follows")];
    parts.push(t("links.views", { n: l.views, views: fmtNumber(l.views) }));
    if (l.lastUsedAt) parts.push(t("links.lastOpened", { when: fmtRelative(l.lastUsedAt) }));
    if (l.expired) parts.push(t("links.expired"));
    else parts.push(l.expiresAt ? t("links.until", { date: fmtDate(l.expiresAt) }) : t("links.noExpiry"));
    if (l.visitors) parts.push(t("links.visitors", { n: l.visitors, size: fmtBytes(l.visitorBytes ?? 0) }));
    return parts.join(" · ");
  }
</script>

<section aria-labelledby="public-links-title">
  <h3 id="public-links-title">{t("links.title")}</h3>
  <p class="dim hint">{t("links.hint")}</p>

  {#if fresh}
    <div class="fresh">
      <div class="row">
        <input class="input grow mono" readonly value={fresh.url} aria-label={t("links.address")} onfocus={(e) => e.currentTarget.select()} />
        <button type="button" class="btn" onclick={copy}><Icon name="copy" size={14} />{t("common.copy")}</button>
      </div>
      <p class="warnline">{t("links.copyNow")}</p>
    </div>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if loading}
    <p class="dim">{t("common.loading")}</p>
  {:else}
    <ul>
      {#each links as l (l.id)}
        <li class:expired={l.expired}>
          <span class="gi" aria-hidden="true"><Icon name="globe" size={16} /></span>
          <span class="body">
            <b class="truncate" dir="auto">{l.label || t("links.untitled")}</b>
            <small class="dim" title={l.createdBy ? t("links.madeBy", { name: l.createdBy }) : undefined}>{details(l)}</small>
          </span>
          <button class="btn small" class:danger={revoking === l.id} disabled={busy} onclick={() => revoke(l)}
            >{revoking === l.id ? t("links.confirmRevoke") : l.expired ? t("common.delete") : t("links.revoke")}</button
          >
        </li>
      {/each}
    </ul>
  {/if}

  {#if creating}
    <form class="new" onsubmit={create}>
      <input class="input grow" bind:value={label} maxlength="100" placeholder={t("links.labelPlaceholder")} aria-label={t("links.label")} />
      <select class="select" bind:value={days} aria-label={t("links.expires")}>
        <option value="1">{t("links.days", { n: 1 })}</option>
        <option value="7">{t("links.days", { n: 7 })}</option>
        <option value="30">{t("links.days", { n: 30 })}</option>
        <option value="90">{t("links.days", { n: 90 })}</option>
        <option value="0">{t("links.noExpiry")}</option>
      </select>
      {#if version}
        <label class="check full">
          <input type="checkbox" bind:checked={pin} />
          <span>{t("links.pin", { v: version })}</span>
        </label>
      {/if}
      <div class="acts">
        <button type="button" class="btn quiet" onclick={() => (creating = false)}>{t("common.cancel")}</button>
        <button type="submit" class="btn primary" disabled={busy}>{t("links.create")}</button>
      </div>
    </form>
  {:else}
    <button class="btn" onclick={() => (creating = true)}><Icon name="plus" size={14} stroke={2} />{t("links.new")}</button>
  {/if}
</section>

<style>
  section {
    display: grid;
    gap: 8px;
    border-block-start: 1px solid var(--line-2);
    padding-block-start: 12px;
  }
  section > .btn {
    justify-self: start;
  }
  h3 {
    font-size: var(--fs-xs);
    font-weight: 500;
    color: var(--mu-2);
  }
  .hint {
    font-size: var(--fs-xs);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 8px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-block: 10px;
    padding-inline: 12px;
    border: 1px solid var(--line-2);
    border-radius: 10px;
    animation: fade-up 0.3s var(--ease);
  }
  li.expired {
    opacity: 0.6;
  }
  li.expired b {
    text-decoration: line-through;
  }
  .gi {
    inline-size: 32px;
    block-size: 32px;
    border-radius: var(--radius);
    display: grid;
    place-items: center;
    background: var(--ac-a);
    color: var(--ac);
    flex: none;
  }
  .body {
    flex: 1;
    min-inline-size: 0;
    display: grid;
  }
  .body b {
    font-weight: 500;
  }
  .body small {
    font-size: var(--fs-xs);
  }
  .fresh {
    display: grid;
    gap: 6px;
    padding: 10px;
    border-radius: 10px;
    background: var(--ac-a);
  }
  .row,
  .new {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .grow {
    flex: 1 1 200px;
  }
  .warnline {
    font-size: var(--fs-xs);
    color: var(--mu);
  }
  .full {
    flex-basis: 100%;
    font-size: var(--fs-sm);
    color: var(--mu);
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-inline-start: auto;
  }
</style>
