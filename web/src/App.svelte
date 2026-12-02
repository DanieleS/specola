<script lang="ts">
  import CommandPalette from "./lib/CommandPalette.svelte";
  import ConnectAgent from "./lib/ConnectAgent.svelte";
  import Gallery from "./lib/Gallery.svelte";
  import { t } from "./lib/i18n.svelte";
  import Login from "./lib/Login.svelte";
  import PageViewer from "./lib/PageViewer.svelte";
  import PublishForm from "./lib/PublishForm.svelte";
  import Settings from "./lib/Settings.svelte";
  import Sidebar from "./lib/Sidebar.svelte";
  import { Unauthorized, UNAUTHORIZED_EVENT } from "./lib/api";
  import { library } from "./lib/library.svelte";
  import * as offline from "./lib/offline.svelte";
  import { nav } from "./lib/router.svelte";
  import { startSession } from "./lib/session";
  import Toasts from "./lib/ui/Toasts.svelte";

  type Route =
    | { name: "list" }
    | { name: "new"; folderId: string | null }
    | { name: "view"; id: string }
    | { name: "settings" }
    | { name: "connect"; client: string | null };

  function parseRoute(path: string): Route {
    const parts = path.split("/").filter(Boolean).map(decodeURIComponent);
    if (parts[0] === "page" && parts[1]) return { name: "view", id: parts[1] };
    if (parts[0] === "new") return { name: "new", folderId: parts[1] ?? null };
    if (parts[0] === "settings") return { name: "settings" };
    if (parts[0] === "connect") return { name: "connect", client: parts[1] ?? null };
    return { name: "list" };
  }

  let route = $derived<Route>(parseRoute(nav.path));
  let auth = $state<"loading" | "in" | "out">("loading");
  let authError = $state("");
  let email = $state("");

  startSession()
    .then((m) => {
      email = m.email || m.sub;
      auth = "in";
      if (!m.offline) offline.sync().catch((e) => console.warn("offline sync:", e));
    })
    .catch((e) => {
      auth = "out";
      if (!(e instanceof Unauthorized)) authError = String(e);
    });

  addEventListener(UNAUTHORIZED_EVENT, () => (auth = "out"));

  // What is kept offline belongs to this user: drop it before signing out.
  async function logout() {
    await offline.clear().catch(() => {});
    location.href = "/auth/logout";
  }

  function keys(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && (e.key === "k" || e.code === "KeyK")) {
      e.preventDefault();
      library.palette = !library.palette;
    }
  }
</script>

<svelte:window onkeydown={keys} />

{#if auth === "out"}
  <Login error={authError} />
{:else if auth === "in"}
  <a class="skip" href="#main">{t("app.skip")}</a>
  <div class="shell">
    <Sidebar {email} onlogout={logout} />
    <main id="main">
      {#key route.name === "view" ? "view" : route.name}
        {#if route.name === "view"}
          <PageViewer id={route.id} />
        {:else if route.name === "settings"}
          <Settings />
        {:else if route.name === "connect"}
          <ConnectAgent client={route.client} />
        {:else if route.name === "new"}
          <PublishForm folderId={route.folderId} />
        {:else}
          <Gallery />
        {/if}
      {/key}
    </main>
  </div>
  {#if library.palette}<CommandPalette onclose={() => (library.palette = false)} />{/if}
{:else}
  <div class="boot" aria-busy="true"><span class="spin"></span></div>
{/if}
<Toasts />

<style>
  .shell {
    display: grid;
    grid-template-columns: 248px minmax(0, 1fr);
    min-block-size: 100dvh;
  }
  main {
    min-inline-size: 0;
    display: flex;
    flex-direction: column;
    min-block-size: 100dvh;
  }
  .boot {
    display: grid;
    place-items: center;
    min-block-size: 100dvh;
  }
  .skip {
    position: absolute;
    inset-inline-start: 8px;
    inset-block-start: -40px;
    z-index: 100;
    padding-block: 6px;
    padding-inline: 10px;
    background: var(--pri);
    color: var(--on-pri);
    border-radius: var(--radius);
  }
  .skip:focus {
    inset-block-start: 8px;
  }
  @media (max-width: 860px) {
    .shell {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
