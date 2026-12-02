<script lang="ts">
  import { api, HttpError, type SearchResult, type TreeItem } from "./api";
  import ConventionsDialog from "./ConventionsDialog.svelte";
  import MoveDialog from "./MoveDialog.svelte";
  import * as offline from "./offline.svelte";
  import ShareDialog from "./ShareDialog.svelte";
  import {
    galleryHref,
    homes,
    parseGalleryHash,
    rememberGallery,
    savedLoc,
    type Crumb,
    type GalleryLoc,
    type Tab,
  } from "./gallerynav";

  let tab = $state<Tab>("mine");
  let stack = $state<Crumb[]>([homes.mine]);
  // A folder link opened fresh: its trail is being looked up.
  let resolving = $state(false);
  let resolveError = $state("");
  let items = $state<TreeItem[]>([]);
  let loading = $state(true);
  let error = $state("");
  let sharing = $state<{ kind: "folder" | "page"; id: string; name: string; version?: number } | null>(null);
  let moving = $state<TreeItem | null>(null);
  let conventionsFor = $state<{ id: string; name: string } | null>(null);
  let menuFor = $state<string | null>(null);

  let here = $derived(stack[stack.length - 1]);
  // Top-level lists (favorites, shared, archived) aren't folders you can add to.
  let canEdit = $derived(offline.net.online && (here.id !== null ? here.role !== "viewer" : tab === "mine"));

  function apply(loc: GalleryLoc) {
    tab = loc.tab;
    stack = loc.stack;
    rememberGallery(galleryHref(loc));
  }

  // Shows what the URL names. Reached by Back and Forward, by links to the
  // gallery, and on load.
  let syncSeq = 0;
  function sync() {
    const at = parseGalleryHash(location.hash);
    // Leaving the gallery (a page, the publish form): App shows that.
    if (!at) return;
    const seq = ++syncSeq;
    resolving = false;
    resolveError = "";
    if ("tab" in at) return apply({ tab: at.tab, stack: [homes[at.tab]] });
    const saved = savedLoc(history.state, at.folder);
    if (saved) return apply(saved);
    resolving = true;
    api
      .folderTrail(at.folder)
      .then((t) => {
        if (seq !== syncSeq) return;
        const home = t.own ? "mine" : "shared";
        const loc: GalleryLoc = { tab: home, stack: [homes[home], ...t.trail] };
        apply(loc);
        history.replaceState({ ...history.state, gallery: loc }, "");
      })
      .catch((e) => {
        if (seq !== syncSeq) return;
        stack = [homes[tab]];
        resolveError = !offline.net.online
          ? "This folder isn't kept on this device. Pages you saved or opened recently are under Offline."
          : e instanceof HttpError && e.status === 404
            ? "This folder doesn't exist, or it isn't shared with you."
            : String(e);
      })
      .finally(() => seq === syncSeq && (resolving = false));
  }
  sync();

  // Moves within the gallery, as a new history entry.
  function navigate(loc: GalleryLoc) {
    const href = galleryHref(loc);
    const snap = $state.snapshot(loc) as GalleryLoc;
    ++syncSeq;
    resolving = false;
    resolveError = "";
    apply(loc);
    if (href !== (location.hash || "#/")) history.pushState({ gallery: snap }, "", href);
    else history.replaceState({ ...history.state, gallery: snap }, "");
  }

  function reload() {
    stack = [...stack];
  }

  // What this device keeps, newest first; read without the network.
  let keptItems = $derived(
    Object.values(offline.index.pages)
      .sort((a, b) => b.usedAt.localeCompare(a.usedAt))
      .map(
        (p): TreeItem => ({
          id: p.id,
          kind: "page",
          name: p.name,
          slug: "",
          version: p.versions.at(-1),
          updatedAt: p.updatedAt,
          role: p.role,
          shared: false,
        }),
      ),
  );

  $effect(() => {
    const crumb = stack[stack.length - 1];
    if (resolving || resolveError) return;
    if (tab === "offline") {
      items = keptItems;
      loading = false;
      error = "";
      return;
    }
    loading = true;
    error = "";
    const load =
      crumb.id !== null
        ? api.tree(crumb.id)
        : tab === "favorites"
          ? api.favorites()
          : tab === "shared"
            ? api.shared()
            : tab === "archived"
              ? api.archived()
              : api.tree(null);
    load
      .then((d) => (items = d))
      .catch((e) =>
        (error = offline.net.online
          ? String(e)
          : "This list isn't kept on this device. Pages you saved or opened recently are under Offline."),
      )
      .finally(() => (loading = false));
  });

  function switchTab(t: Tab) {
    navigate({ tab: t, stack: [homes[t]] });
  }

  function open(it: TreeItem) {
    if (tab === "archived") return;
    if (it.kind === "folder") navigate({ tab, stack: [...stack, { id: it.id, name: it.name, role: it.role }] });
    else location.hash = `#/p/${it.id}`;
  }

  function goTo(i: number) {
    if (i < stack.length - 1) navigate({ tab, stack: stack.slice(0, i + 1) });
  }

  async function act(fn: () => Promise<unknown>) {
    menuFor = null;
    try {
      await fn();
      reload();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  function newFolder() {
    const name = prompt("Folder name");
    if (name) act(() => api.createFolder(name, here.id));
  }

  function rename(it: TreeItem) {
    const name = prompt(`Rename “${it.name}”`, it.name);
    if (name && name.trim() !== it.name) act(() => api.rename(it.kind, it.id, name.trim()));
  }

  // Flipped in place so the star answers at once; reverted if the call fails.
  // In Favorites an unstarred item goes on the next reload, not under the cursor.
  async function toggleFavorite(it: TreeItem) {
    const on = !it.favorite;
    it.favorite = on;
    try {
      await api.setFavorite(it.kind, it.id, on);
    } catch (e) {
      it.favorite = !on;
      error = e instanceof Error ? e.message : String(e);
    }
  }

  function archive(it: TreeItem) {
    const what = it.kind === "folder" ? "This folder and everything in it" : "This page";
    if (confirm(`Archive “${it.name}”? ${what} will be hidden, also from people it's shared with. You can restore it from Archived.`))
      act(() => api.archive(it.kind, it.id));
  }

  // Search
  let query = $state("");
  let results = $state<SearchResult[] | null>(null);
  let searchError = $state("");
  let searchSeq = 0;

  // Debounced; a stale response never overwrites a newer one.
  $effect(() => {
    const q = query.trim();
    if (!q) {
      results = null;
      return;
    }
    const seq = ++searchSeq;
    const t = setTimeout(() => {
      api
        .search(q)
        .then((r) => seq === searchSeq && ((results = r), (searchError = "")))
        .catch((e) => seq === searchSeq && (searchError = String(e)));
    }, 250);
    return () => clearTimeout(t);
  });

  const fmt = (s: string) => new Date(s).toLocaleDateString();
  const subtitle = (it: TreeItem) =>
    [
      tab === "archived" && "archived",
      tab === "offline" && (offline.index.pages[it.id]?.pinned ? "saved" : "recent"),
      it.kind === "page" && `v${it.version}`,
      fmt(it.updatedAt),
    ]
      .filter(Boolean)
      .join(" · ");
  const tabClass = (t: Tab) =>
    "px-3 py-1.5 rounded-md whitespace-nowrap " + (tab === t ? "bg-white/10 text-white" : "text-white/50 hover:text-white/80");
  const btn = "text-sm px-3 py-1.5 rounded-md border border-white/15 hover:bg-white/5";
  const menuItem = "block w-full text-left px-3 py-1.5 text-sm hover:bg-white/10";
</script>

<svelte:window onclick={() => (menuFor = null)} onpopstate={sync} />

<div class="max-w-5xl mx-auto px-5 py-6">
  <div class="flex flex-wrap items-center justify-between gap-3 text-sm mb-4">
    <div class="flex gap-1 max-w-full overflow-x-auto">
      <button class={tabClass("mine")} onclick={() => switchTab("mine")}>My pages</button>
      <button class={tabClass("favorites")} onclick={() => switchTab("favorites")}>Favorites</button>
      <button class={tabClass("shared")} onclick={() => switchTab("shared")}>Shared with me</button>
      {#if offline.supported}
        <button class={tabClass("offline")} onclick={() => switchTab("offline")}>Offline</button>
      {/if}
      <button class={tabClass("archived")} onclick={() => switchTab("archived")}>Archived</button>
    </div>
    <input
      type="search"
      bind:value={query}
      placeholder="Search pages"
      aria-label="Search pages"
      class="w-full sm:w-64 px-3 py-1.5 rounded-md bg-white/5 border border-white/15 focus:border-amber-400 outline-none"
    />
  </div>

  {#if query.trim()}
    {#if searchError}
      <p class="text-red-400">{searchError}</p>
    {:else if results === null}
      <p class="text-white/40">Searching…</p>
    {:else if results.length === 0}
      <p class="text-white/40 py-10 text-center">No pages match “{query.trim()}”.</p>
    {:else}
      <ul class="space-y-2">
        {#each results as r (r.id)}
          <li>
            <a
              href={`#/p/${r.id}`}
              class="block p-4 rounded-lg border border-white/10 bg-white/[0.03] hover:bg-white/[0.06] hover:border-white/20 transition"
            >
              <div class="flex items-center gap-2">
                <span class="font-medium truncate">{r.name}</span>
                <span class="text-xs text-white/40">v{r.version}</span>
                {#if r.role !== "owner"}
                  <span class="text-[10px] uppercase tracking-wide text-white/50 border border-white/15 rounded px-1.5 py-0.5"
                    >{r.role}</span
                  >
                {/if}
              </div>
              {#if r.snippet}
                <!-- Safe: the server escapes the text and only adds <mark> tags. -->
                <p class="snippet text-sm text-white/60 mt-1">{@html r.snippet}</p>
              {/if}
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  {:else}
    <div class="flex flex-wrap items-center justify-between gap-3 mb-5">
      <nav class="flex items-center gap-1 text-sm text-white/60 min-w-0">
        {#each stack as c, i}
          {#if i > 0}<span class="text-white/25">/</span>{/if}
          <button class="hover:text-white/90 truncate" onclick={() => goTo(i)}>{c.name}</button>
        {/each}
      </nav>
      <div class="flex flex-wrap gap-2" class:hidden={resolving || resolveError}>
        {#if here.id !== null && here.role === "owner" && offline.net.online}
          <button class={btn} onclick={() => here.id && (sharing = { kind: "folder", id: here.id, name: here.name })}
            >Share</button
          >
          <button
            class={btn}
            title="What agents should use when they publish in this folder"
            onclick={() => here.id && (conventionsFor = { id: here.id, name: here.name })}>Conventions</button
          >
        {/if}
        {#if canEdit}
          <button class={btn} onclick={newFolder}>+ Folder</button>
          <a class={btn} href={here.id ? `#/new/${here.id}` : "#/new"}>+ Page</a>
        {/if}
      </div>
    </div>

    {#if resolveError}
      <p class="text-red-400">{resolveError}</p>
    {:else if loading || resolving}
      <p class="text-white/40">Loading…</p>
    {:else if error}
      <p class="text-red-400">{error}</p>
    {:else if items.length === 0}
      <div class="text-center py-20 text-white/40">
        {#if tab === "favorites" && here.id === null}
          <p>No favorites yet. Star a page or folder to find it here.</p>
        {:else if tab === "shared" && here.id === null}
          <p>Nothing has been shared with you yet.</p>
        {:else if tab === "archived"}
          <p>Nothing archived.</p>
        {:else if tab === "offline"}
          <p>Nothing kept on this device yet. Pages you open are kept here, and pages you save for offline stay.</p>
        {:else}
          <p>Nothing here yet.</p>
          {#if canEdit}
            <a href={here.id ? `#/new/${here.id}` : "#/new"} class="text-amber-400 hover:underline">Publish a page →</a>
          {/if}
        {/if}
      </div>
    {:else}
      <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
        {#each items as it (it.id)}
          <div class="relative">
            <button
              class="w-full h-full text-left p-4 rounded-lg border border-white/10 bg-white/[0.03] hover:bg-white/[0.06] hover:border-white/20 transition"
              onclick={() => open(it)}
            >
              <div class="flex items-start justify-between mb-2">
                <span class="flex items-center gap-1.5">
                  <span class="text-2xl">{it.kind === "folder" ? "📁" : "📄"}</span>
                  {#if it.conventions}
                    <span class="text-amber-400/80" title="Has conventions for agents">
                      <svg
                        class="w-3.5 h-3.5"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        stroke-linecap="round"
                        role="img"
                        aria-label="Has conventions for agents"
                        ><path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12" /><circle cx="16" cy="6" r="2" /><circle
                          cx="10"
                          cy="12"
                          r="2"
                        /><circle cx="18" cy="18" r="2" /></svg
                      >
                    </span>
                  {/if}
                </span>
                {#if it.role !== "owner"}
                  <span class="text-[10px] uppercase tracking-wide text-white/50 border border-white/15 rounded px-1.5 py-0.5"
                    >{it.role}</span
                  >
                {:else if it.shared}
                  <span
                    class="text-[10px] uppercase tracking-wide text-amber-400/80 border border-amber-400/30 rounded px-1.5 py-0.5"
                    >shared</span
                  >
                {/if}
              </div>
              <div class="font-medium truncate">{it.name}</div>
              <!-- Room on the right for the star and the ⋯ that sit over this line. -->
              <div class="text-xs text-white/40 mt-1 pr-16">{subtitle(it)}</div>
              {#if tab === "archived" && it.backendPurgeAt}
                <!-- Pages dormant long enough lose their backend data (docs/page-backends.md, "Data lifecycle"). -->
                <div data-purge-notice class="text-xs text-red-300/90 mt-1 pr-16">
                  {it.kind === "folder" ? "Backend data of pages inside will be deleted from" : "Backend data will be deleted on"}
                  {new Date(it.backendPurgeAt).toLocaleDateString(undefined, { dateStyle: "long" })}
                </div>
              {/if}
            </button>

            {#if tab === "offline"}
              <button
                class="absolute bottom-3 right-3 text-xs px-2 py-1 rounded border border-white/15 hover:bg-white/10"
                title="Remove the copy kept on this device"
                onclick={() => offline.remove(it.id)}>Remove</button
              >
            {:else if tab !== "archived"}
              <button
                class="absolute bottom-3 {it.role === 'viewer' ? 'right-3' : 'right-10'} w-7 h-7 rounded hover:bg-white/10 {it.favorite
                  ? 'text-amber-400'
                  : 'text-white/30 hover:text-amber-300'}"
                aria-label={it.favorite ? `Remove ${it.name} from favorites` : `Add ${it.name} to favorites`}
                aria-pressed={!!it.favorite}
                onclick={() => toggleFavorite(it)}>{it.favorite ? "★" : "☆"}</button
              >
            {/if}
            {#if tab === "archived"}
              <button
                class="absolute bottom-3 right-3 text-xs px-2 py-1 rounded border border-white/15 hover:bg-white/10"
                onclick={() => act(() => api.unarchive(it.kind, it.id))}>Restore</button
              >
            {:else if it.role !== "viewer" && tab !== "offline"}
              <button
                class="absolute bottom-3 right-3 w-7 h-7 rounded text-white/50 hover:text-white hover:bg-white/10"
                aria-label={`Actions for ${it.name}`}
                aria-haspopup="menu"
                aria-expanded={menuFor === it.id}
                onclick={(e) => {
                  e.stopPropagation();
                  menuFor = menuFor === it.id ? null : it.id;
                }}>⋯</button
              >
              {#if menuFor === it.id}
                <div
                  role="menu"
                  tabindex="-1"
                  class="absolute right-3 top-full -mt-2 z-10 w-36 py-1 rounded-md border border-white/10 bg-[#1a1e27] shadow-lg"
                  onclick={(e) => e.stopPropagation()}
                  onkeydown={(e) => e.key === "Escape" && (menuFor = null)}
                >
                  <button role="menuitem" class={menuItem} onclick={() => rename(it)}>Rename</button>
                  <button
                    role="menuitem"
                    class={menuItem}
                    onclick={() => {
                      menuFor = null;
                      moving = it;
                    }}>Move…</button
                  >
                  {#if it.role === "owner"}
                    <button
                      role="menuitem"
                      class={menuItem}
                      onclick={() => {
                        menuFor = null;
                        sharing = { kind: it.kind, id: it.id, name: it.name, version: it.version };
                      }}>Share…</button
                    >
                    {#if it.kind === "folder"}
                      <button
                        role="menuitem"
                        class={menuItem}
                        onclick={() => {
                          menuFor = null;
                          conventionsFor = { id: it.id, name: it.name };
                        }}>Conventions…</button
                      >
                    {/if}
                    <button role="menuitem" class={menuItem + " text-red-300"} onclick={() => archive(it)}>Archive</button>
                  {/if}
                </div>
              {/if}
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  {/if}
</div>

{#if sharing}
  <ShareDialog
    kind={sharing.kind}
    id={sharing.id}
    name={sharing.name}
    version={sharing.version}
    onclose={(changed) => {
      sharing = null;
      if (changed) reload();
    }}
  />
{/if}

{#if conventionsFor}
  <ConventionsDialog
    id={conventionsFor.id}
    name={conventionsFor.name}
    onclose={(changed) => {
      conventionsFor = null;
      if (changed) reload();
    }}
  />
{/if}

{#if moving}
  <MoveDialog
    item={moving}
    start={stack}
    onclose={(moved) => {
      moving = null;
      if (moved) reload();
    }}
  />
{/if}

<style>
  .snippet :global(mark) {
    background: rgb(251 191 36 / 0.25);
    color: inherit;
    border-radius: 2px;
    padding: 0 1px;
  }
</style>
