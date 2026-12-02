<script lang="ts">
  import ConnectAgent from "./lib/ConnectAgent.svelte";
  import Gallery from "./lib/Gallery.svelte";
  import Login from "./lib/Login.svelte";
  import Logo from "./lib/Logo.svelte";
  import PageViewer from "./lib/PageViewer.svelte";
  import PublishForm from "./lib/PublishForm.svelte";
  import Settings from "./lib/Settings.svelte";
  import { Unauthorized, UNAUTHORIZED_EVENT } from "./lib/api";
  import * as offline from "./lib/offline.svelte";
  import { nav } from "./lib/router.svelte";
  import { startSession } from "./lib/session";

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
  async function logout(e: MouseEvent) {
    e.preventDefault();
    await offline.clear().catch(() => {});
    location.href = "/auth/logout";
  }
</script>

{#if auth === "out"}
  <Login error={authError} />
{:else if auth === "in"}
  <div class="min-h-screen flex flex-col">
    <header class="flex items-center justify-between gap-3 px-4 sm:px-5 h-14 border-b border-white/10">
      <a href="/" class="flex items-center gap-2 font-semibold tracking-tight text-lg">
        <Logo class="w-5 h-5 text-amber-400" />
        Specola
      </a>
      <div class="flex items-center gap-3 sm:gap-4 text-sm">
        {#if offline.net.online}
          <a href="/new" class="whitespace-nowrap px-3 py-1.5 rounded-md bg-amber-500 text-black font-medium hover:bg-amber-400">
            New page
          </a>
        {:else}
          <span
            class="text-[10px] uppercase tracking-wide text-amber-400/80 border border-amber-400/30 rounded px-1.5 py-0.5"
            title="Showing what this device keeps for offline">offline</span
          >
        {/if}
        {#if email}<span class="text-white/50 hidden sm:inline">{email}</span>{/if}
        <!-- On a phone the links are icons, so the header fits. -->
        <a
          href="#/connect"
          class={route.name === "connect" ? "text-white" : "text-white/50 hover:text-white/80"}
          title="Connect a coding agent through MCP"
          aria-label="Connect an agent"
          aria-current={route.name === "connect" ? "page" : undefined}
          ><span class="hidden sm:inline whitespace-nowrap">Connect agent</span><span class="sm:hidden"
            ><svg
              class="w-5 h-5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
              ><path d="M9 7V3M15 7V3M6 7h12v4a6 6 0 0 1-12 0V7zM12 17v4" /></svg
            ></span
          ></a
        >
        <a
          href="/settings"
          class={route.name === "settings" ? "text-white" : "text-white/50 hover:text-white/80"}
          title="Preferences for agents"
          aria-label="Preferences"
          aria-current={route.name === "settings" ? "page" : undefined}
          ><span class="hidden sm:inline">Preferences</span><span class="sm:hidden"
            ><svg
              class="w-5 h-5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              aria-hidden="true"
              ><path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12" /><circle cx="16" cy="6" r="2" /><circle
                cx="10"
                cy="12"
                r="2"
              /><circle cx="18" cy="18" r="2" /></svg
            ></span
          ></a
        >
        <a href="/auth/logout" onclick={logout} class="whitespace-nowrap text-white/50 hover:text-white/80">Logout</a>
      </div>
    </header>

    <main class="flex-1">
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
    </main>
  </div>
{/if}
