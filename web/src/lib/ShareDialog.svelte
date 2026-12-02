<script lang="ts">
  // Who can open an item: people (directly, or through a folder above it)
  // and, for a page, anyone holding one of its public links. A sentence at
  // the bottom says it plainly.
  import { api, type InheritedShare, type ItemKind, type PublicLink, type Share } from "./api";
  import { fmtList, t } from "./i18n.svelte";
  import PublicLinks from "./PublicLinks.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Icon from "./ui/Icon.svelte";

  let {
    kind,
    id,
    name,
    version,
    onclose,
  }: {
    kind: ItemKind;
    id: string;
    name: string;
    /** The page's current version, offered for pinning a public link. */
    version?: number;
    onclose: (changed: boolean) => void;
  } = $props();

  let shares = $state<Share[]>([]);
  let inherited = $state<InheritedShare[]>([]);
  let links = $state<PublicLink[]>([]);
  let loading = $state(true);
  let email = $state("");
  let role = $state<Share["role"]>("viewer");
  let busy = $state(false);
  let error = $state("");
  let changed = false;

  async function load() {
    try {
      [shares, inherited] = await Promise.all([api.shares(kind, id), api.inheritedShares(kind, id).catch(() => [])]);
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
      changed = true;
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function add(e: Event) {
    e.preventDefault();
    if (!email.trim()) return;
    run(async () => {
      await api.share(kind, id, email.trim(), role);
      email = "";
    });
  }

  const label = (s: Share) => s.name || s.email || s.sub;
  const initial = (s: Share) => [...label(s)][0]?.toUpperCase() ?? "?";

  // Everyone who sees it, once each: direct shares win over a folder's.
  let people = $derived([...shares.map(label), ...inherited.filter((i) => !shares.some((s) => s.sub === i.sub)).map(label)]);
  let working = $derived(links.filter((l) => !l.expired));
  let summary = $derived(
    people.length === 0 && working.length === 0
      ? t("shareDlg.onlyYou")
      : people.length && working.length
        ? t("shareDlg.peopleAndLink", { people: people.length <= 2 ? fmtList(people) : t("share.people", { n: people.length }), n: working.length })
        : people.length
          ? t("shareDlg.peopleOnly", { people: people.length <= 3 ? fmtList(people) : t("share.people", { n: people.length }) })
          : t("shareDlg.linkOnly", { n: working.length }),
  );
</script>

<Dialog title={t("shareDlg.title", { name })} onclose={() => onclose(changed)} wide>
  <form onsubmit={add} class="invite">
    <input
      class="input grow"
      type="email"
      bind:value={email}
      required
      placeholder={t("shareDlg.emailPlaceholder")}
      aria-label={t("shareDlg.email")}
      autocomplete="off"
    />
    <select class="select" bind:value={role} aria-label={t("shareDlg.role")}>
      <option value="viewer">{t("shareDlg.canView")}</option>
      <option value="editor">{t("shareDlg.canEdit")}</option>
    </select>
    <button type="submit" class="btn primary" disabled={busy || !email.trim()}>{t("shareDlg.invite")}</button>
  </form>
  <p class="hint dim">
    {kind === "folder" ? t("shareDlg.folderHint") + " " : ""}{t("shareDlg.signedInHint")}
  </p>

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  <section aria-labelledby="who-title">
    <h3 id="who-title">{t("shareDlg.whoHasAccess")}</h3>
    {#if loading}
      <p class="dim">{t("common.loading")}</p>
    {:else}
      <ul class="who">
        <li>
          <span class="ava you" aria-hidden="true"><Icon name="person" size={14} /></span>
          <span class="nm">{t("shareDlg.you")}</span>
          <span class="role dim">{t("shareDlg.owner")}</span>
        </li>
        {#each shares as s (s.sub)}
          <li>
            <span class="ava" aria-hidden="true">{initial(s)}</span>
            <span class="nm">
              <span class="truncate" dir="auto">{label(s)}</span>
              {#if s.email && s.email !== label(s)}<small class="dim truncate">{s.email}</small>{/if}
            </span>
            <select
              class="select small"
              value={s.role}
              disabled={busy}
              aria-label={t("shareDlg.roleFor", { name: label(s) })}
              onchange={(e) =>
                run(() => api.setShareRole(kind, id, s.sub, (e.currentTarget as HTMLSelectElement).value as Share["role"]))}
            >
              <option value="viewer">{t("shareDlg.canView")}</option>
              <option value="editor">{t("shareDlg.canEdit")}</option>
            </select>
            <button
              class="icon-btn"
              disabled={busy}
              aria-label={t("shareDlg.removeFor", { name: label(s) })}
              title={t("common.remove")}
              onclick={() => run(() => api.unshare(kind, id, s.sub))}><Icon name="close" size={15} /></button
            >
          </li>
        {/each}
        {#each inherited.filter((i) => !shares.some((s) => s.sub === i.sub)) as s (s.sub)}
          <li class="inh">
            <span class="ava" aria-hidden="true">{initial(s)}</span>
            <span class="nm">
              <span class="truncate" dir="auto">{label(s)}</span>
              <small class="dim truncate"
                ><Icon name="folder" size={11} />
                <a class="link" href={`/folder/${encodeURIComponent(s.folderId)}`} onclick={() => onclose(changed)}
                  >{t("shareDlg.throughFolder", { folder: s.folderName })}</a
                ></small
              >
            </span>
            <span class="role dim">{s.role === "editor" ? t("shareDlg.canEdit") : t("shareDlg.canView")}</span>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  {#if kind === "page"}
    <PublicLinks {id} {version} bind:links onchange={() => (changed = true)} />
  {/if}

  {#snippet footer()}
    <p class="summary"><Icon name="eye" size={15} /><span>{summary}</span></p>
    <button class="btn primary" onclick={() => onclose(changed)}>{t("common.done")}</button>
  {/snippet}
</Dialog>

<style>
  .invite {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .grow {
    flex: 1 1 220px;
  }
  .hint {
    font-size: var(--fs-xs);
    margin-block-start: -6px;
  }
  h3 {
    font-size: var(--fs-xs);
    font-weight: 500;
    color: var(--mu-2);
    margin-block-end: 4px;
  }
  .who {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .who li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-block: 6px;
    min-block-size: 44px;
  }
  .ava {
    inline-size: 30px;
    block-size: 30px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--raise-2);
    font-size: 12px;
    font-weight: 600;
    flex: none;
  }
  .ava.you {
    background: var(--ac);
    color: var(--on-ac);
  }
  .nm {
    flex: 1;
    min-inline-size: 0;
    display: grid;
  }
  .nm small {
    font-size: var(--fs-xs);
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .role {
    font-size: var(--fs-sm);
  }
  .select.small {
    min-block-size: 28px;
    font-size: var(--fs-sm);
  }
  .summary {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--mu);
    font-size: var(--fs-sm);
  }
  .summary :global(.icon) {
    flex: none;
  }
</style>
