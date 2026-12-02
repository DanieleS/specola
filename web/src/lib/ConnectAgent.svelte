<script lang="ts">
  import { api, type McpState } from "./api";

  let { client = null }: { client?: string | null } = $props();

  type Step = { text: string; code?: string; file?: string };
  type Guide = {
    id: string;
    name: string;
    /** One-click install, when the client offers a link for it. */
    install?: { href: string; label: string };
    steps: Step[];
    /** How to sign in, when the client needs a command or a click for it. */
    signIn?: Step;
    docs: string;
  };

  const STORAGE_KEY = "specola.connect.client";
  const NAME = "specola";

  let mcp = $state<McpState | null>(null);
  let error = $state("");
  let copied = $state("");

  api
    .me()
    .then((m) => (mcp = m.mcp ?? { mode: "" }))
    .catch((e) => (error = e instanceof Error ? e.message : String(e)));

  function remembered(): string | null {
    try {
      return localStorage.getItem(STORAGE_KEY);
    } catch {
      return null;
    }
  }

  function json(v: unknown): string {
    return JSON.stringify(v, null, 2);
  }

  function guides(url: string): Guide[] {
    const cursorConfig = btoa(JSON.stringify({ url }));
    const vscodeConfig = encodeURIComponent(JSON.stringify({ name: NAME, type: "http", url }));
    return [
      {
        id: "claude-code",
        name: "Claude Code",
        steps: [
          {
            text: "Add the server, for every project:",
            code: `claude mcp add --transport http --scope user ${NAME} ${url}`,
          },
        ],
        signIn: { text: "Start Claude Code, run /mcp, pick specola and choose Authenticate.", code: "/mcp" },
        docs: "https://docs.claude.com/en/docs/claude-code/mcp",
      },
      {
        id: "claude-desktop",
        name: "Claude Desktop & claude.ai",
        steps: [
          { text: "Open Settings → Connectors and choose Add custom connector." },
          { text: "Name it Specola and paste the server URL:", code: url },
        ],
        signIn: { text: "Choose Connect on the new connector; enable it in a chat from the tools menu." },
        docs: "https://support.claude.com/en/articles/11175166",
      },
      {
        id: "cursor",
        name: "Cursor",
        install: {
          href: `cursor://anysphere.cursor-deeplink/mcp/install?name=${NAME}&config=${encodeURIComponent(cursorConfig)}`,
          label: "Add to Cursor",
        },
        steps: [
          {
            text: "Or add it by hand to ~/.cursor/mcp.json (all projects) or .cursor/mcp.json (one project):",
            file: "~/.cursor/mcp.json",
            code: json({ mcpServers: { [NAME]: { url } } }),
          },
        ],
        signIn: { text: "Open Cursor Settings → MCP and choose Needs login (or Connect) next to specola." },
        docs: "https://docs.cursor.com/context/mcp",
      },
      {
        id: "vscode",
        name: "VS Code (Copilot)",
        install: { href: `vscode:mcp/install?${vscodeConfig}`, label: "Add to VS Code" },
        steps: [
          { text: "Or from a terminal:", code: `code --add-mcp '${JSON.stringify({ name: NAME, type: "http", url })}'` },
          {
            text: "Or for one workspace, in .vscode/mcp.json:",
            file: ".vscode/mcp.json",
            code: json({ servers: { [NAME]: { type: "http", url } } }),
          },
        ],
        signIn: { text: "Start the server (the Start action above it in mcp.json, or MCP: List Servers) and allow the sign-in. Use it from Copilot Chat in Agent mode." },
        docs: "https://code.visualstudio.com/docs/copilot/chat/mcp-servers",
      },
      {
        id: "codex",
        name: "Codex CLI",
        steps: [
          { text: "Add the server:", code: `codex mcp add ${NAME} --url ${url}` },
          {
            text: "Or by hand, in ~/.codex/config.toml:",
            file: "~/.codex/config.toml",
            code: `[mcp_servers.${NAME}]\nurl = "${url}"`,
          },
        ],
        signIn: { text: "Sign in:", code: `codex mcp login ${NAME}` },
        docs: "https://developers.openai.com/codex/mcp",
      },
      {
        id: "gemini",
        name: "Gemini CLI",
        steps: [
          { text: "Add the server for every project:", code: `gemini mcp add --transport http --scope user ${NAME} ${url}` },
          {
            text: "Or by hand, in ~/.gemini/settings.json:",
            file: "~/.gemini/settings.json",
            code: json({ mcpServers: { [NAME]: { httpUrl: url } } }),
          },
        ],
        signIn: { text: "Inside Gemini CLI:", code: `/mcp auth ${NAME}` },
        docs: "https://github.com/google-gemini/gemini-cli/blob/main/docs/tools/mcp-server.md",
      },
      {
        id: "windsurf",
        name: "Windsurf",
        steps: [
          {
            text: "Open Windsurf Settings → Cascade → MCP Servers → View raw config, and add:",
            file: "~/.codeium/windsurf/mcp_config.json",
            code: json({ mcpServers: { [NAME]: { serverUrl: url } } }),
          },
        ],
        signIn: { text: "Refresh the MCP servers; Windsurf opens the sign-in in your browser." },
        docs: "https://docs.windsurf.com/windsurf/cascade/mcp",
      },
      {
        id: "opencode",
        name: "opencode",
        steps: [
          {
            text: "Add it to ~/.config/opencode/opencode.json (or opencode.json in a project):",
            file: "opencode.json",
            code: json({ $schema: "https://opencode.ai/config.json", mcp: { [NAME]: { type: "remote", url } } }),
          },
        ],
        signIn: { text: "Sign in:", code: `opencode mcp auth ${NAME}` },
        docs: "https://opencode.ai/docs/mcp-servers/",
      },
      {
        id: "other",
        name: "Other clients",
        steps: [
          { text: "Specola speaks MCP over Streamable HTTP at:", code: url },
          {
            text: "A client that only runs local (stdio) servers can reach it through mcp-remote:",
            code: json({ mcpServers: { [NAME]: { command: "npx", args: ["-y", "mcp-remote", url] } } }),
          },
        ],
        docs: "https://modelcontextprotocol.io/docs/learn/client-concepts",
      },
    ];
  }

  let list = $derived(mcp?.url ? guides(mcp.url) : []);
  let wanted = $derived(client ?? remembered());
  let current = $derived(list.find((g) => g.id === wanted) ?? list[0]);

  function choose(id: string) {
    try {
      localStorage.setItem(STORAGE_KEY, id);
    } catch {
      // Only a convenience.
    }
    location.hash = `#/connect/${id}`;
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = text;
      setTimeout(() => (copied = ""), 1500);
    } catch {
      prompt("Copy this", text);
    }
  }

  const card = "rounded-lg border border-white/10 bg-white/[0.03] p-4 sm:p-5";
</script>

{#snippet code(text: string, file?: string)}
  {#if file}
    <div class="mt-2 rounded-md border border-white/10 bg-black/40 overflow-hidden">
      <div class="flex items-center justify-between gap-2 px-3 py-1.5 border-b border-white/10 text-xs text-white/40">
        <span class="truncate font-mono">{file}</span>
        {@render copyButton(text)}
      </div>
      <pre class="px-3 py-2.5 overflow-x-auto font-mono text-[13px] leading-relaxed text-white/85"><code>{text}</code></pre>
    </div>
  {:else}
    <!-- A command or a URL: wrapped, so it reads on a phone. -->
    <div class="mt-2 flex items-start gap-2 rounded-md border border-white/10 bg-black/40 pl-3 pr-1.5 py-1.5">
      <pre
        class="flex-1 min-w-0 py-1 whitespace-pre-wrap [overflow-wrap:anywhere] font-mono text-[13px] leading-relaxed text-white/85"><code
          >{text}</code
        ></pre>
      {@render copyButton(text)}
    </div>
  {/if}
{/snippet}

{#snippet copyButton(text: string)}
  <button
    type="button"
    onclick={() => copy(text)}
    class="shrink-0 px-2 py-0.5 rounded border border-white/15 text-xs text-white/70 hover:text-white hover:border-white/30"
    >{copied === text ? "Copied" : "Copy"}</button
  >
{/snippet}

<div class="max-w-3xl mx-auto px-4 sm:px-5 py-6">
  <h1 class="text-xl font-semibold mb-1">Connect an agent</h1>
  <p class="text-sm text-white/60 mb-6">
    Add Specola to your coding agent as an MCP server, and it can publish, update, organise and share pages for you,
    in your gallery. What it should use when it makes a page is in
    <a href="#/settings" class="text-amber-400 hover:text-amber-300">Preferences</a>.
  </p>

  {#if error}
    <p class="text-red-400 text-sm">{error}</p>
  {:else if !mcp}
    <p class="text-white/40">Loading…</p>
  {:else if !mcp.url || !current}
    <div class={card}>
      <h2 class="font-semibold mb-1">The MCP endpoint is off</h2>
      <p class="text-sm text-white/60">
        This Specola has no OIDC issuer configured, so agents can't sign in to it. Ask whoever runs it to set
        <code class="font-mono text-white/80">SPECOLA_OIDC_ISSUER</code>.
      </p>
    </div>
  {:else}
    <section class="{card} mb-4">
      <h2 class="font-semibold mb-1">Server URL</h2>
      {@render code(mcp.url)}
      <p class="text-xs text-white/50 mt-3 leading-relaxed">
        {#if mcp.mode === "oauth"}
          The first time the agent connects, it opens your browser to sign in with the same account you use here. The
          agent then acts as you: it sees what you can see, and what it publishes is yours.
        {:else}
          Local development: no sign-in, every agent acts as the dev user. The endpoint only answers on localhost.
        {/if}
      </p>
    </section>

    <div class="flex flex-wrap gap-1.5 mb-4" role="tablist" aria-label="Agent">
      {#each list as g (g.id)}
        <button
          type="button"
          role="tab"
          aria-selected={g.id === current.id}
          onclick={() => choose(g.id)}
          class="px-3 py-1.5 rounded-md text-sm border transition {g.id === current.id
            ? 'border-amber-400/70 bg-amber-400/[0.07] text-white'
            : 'border-white/15 text-white/60 hover:text-white/85 hover:border-white/25'}">{g.name}</button
        >
      {/each}
    </div>

    <div class={card} role="tabpanel" aria-label={current.name}>
      {#if current.install}
        <a
          href={current.install.href}
          class="inline-block mb-4 px-4 py-2 rounded-md bg-amber-500 text-black text-sm font-medium hover:bg-amber-400"
          >{current.install.label}</a
        >
      {/if}
      <ol class="space-y-4 list-decimal list-outside pl-5 marker:text-white/40">
        {#each current.steps as s, i (i)}
          <li class="text-sm text-white/80">
            {s.text}
            {#if s.code}{@render code(s.code, s.file)}{/if}
          </li>
        {/each}
        {#if current.signIn && mcp.mode === "oauth"}
          <li class="text-sm text-white/80">
            {current.signIn.text}
            {#if current.signIn.code}{@render code(current.signIn.code)}{/if}
          </li>
        {/if}
        <li class="text-sm text-white/80">
          Try it: ask the agent to <em>“publish a page on Specola that explains …”</em>, and it shows up in your gallery.
        </li>
      </ol>
      <p class="text-xs text-white/40 mt-5">
        Menus and commands change between versions:
        <a href={current.docs} target="_blank" rel="noopener noreferrer" class="text-amber-400/80 hover:text-amber-300"
          >{current.name} docs on MCP</a
        >.
      </p>
    </div>
  {/if}
</div>
