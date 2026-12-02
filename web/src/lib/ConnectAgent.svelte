<script lang="ts">
  import { api, type McpState } from "./api";
  import { t } from "./i18n.svelte";
  import { navigate } from "./router.svelte";
  import Icon from "./ui/Icon.svelte";
  import PageBar from "./ui/PageBar.svelte";
  import { toast } from "./ui/toast.svelte";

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
            text: t("connect.cc.add"),
            code: `claude mcp add --transport http --scope user ${NAME} ${url}`,
          },
        ],
        signIn: { text: t("connect.cc.signIn"), code: "/mcp" },
        docs: "https://docs.claude.com/en/docs/claude-code/mcp",
      },
      {
        id: "claude-desktop",
        name: "Claude Desktop & claude.ai",
        steps: [
          { text: t("connect.cd.open") },
          { text: t("connect.cd.name"), code: url },
        ],
        signIn: { text: t("connect.cd.signIn") },
        docs: "https://support.claude.com/en/articles/11175166",
      },
      {
        id: "cursor",
        name: "Cursor",
        install: {
          href: `cursor://anysphere.cursor-deeplink/mcp/install?name=${NAME}&config=${encodeURIComponent(cursorConfig)}`,
          label: t("connect.cursor.install"),
        },
        steps: [
          {
            text: t("connect.cursor.hand"),
            file: "~/.cursor/mcp.json",
            code: json({ mcpServers: { [NAME]: { url } } }),
          },
        ],
        signIn: { text: t("connect.cursor.signIn") },
        docs: "https://docs.cursor.com/context/mcp",
      },
      {
        id: "vscode",
        name: "VS Code (Copilot)",
        install: { href: `vscode:mcp/install?${vscodeConfig}`, label: t("connect.vscode.install") },
        steps: [
          { text: t("connect.vscode.terminal"), code: `code --add-mcp '${JSON.stringify({ name: NAME, type: "http", url })}'` },
          {
            text: t("connect.vscode.workspace"),
            file: ".vscode/mcp.json",
            code: json({ servers: { [NAME]: { type: "http", url } } }),
          },
        ],
        signIn: { text: t("connect.vscode.signIn") },
        docs: "https://code.visualstudio.com/docs/copilot/chat/mcp-servers",
      },
      {
        id: "codex",
        name: "Codex CLI",
        steps: [
          { text: t("connect.addServer"), code: `codex mcp add ${NAME} --url ${url}` },
          {
            text: t("connect.byHand", { file: "~/.codex/config.toml" }),
            file: "~/.codex/config.toml",
            code: `[mcp_servers.${NAME}]\nurl = "${url}"`,
          },
        ],
        signIn: { text: t("connect.signIn"), code: `codex mcp login ${NAME}` },
        docs: "https://developers.openai.com/codex/mcp",
      },
      {
        id: "gemini",
        name: "Gemini CLI",
        steps: [
          { text: t("connect.cc.add"), code: `gemini mcp add --transport http --scope user ${NAME} ${url}` },
          {
            text: t("connect.byHand", { file: "~/.gemini/settings.json" }),
            file: "~/.gemini/settings.json",
            code: json({ mcpServers: { [NAME]: { httpUrl: url } } }),
          },
        ],
        signIn: { text: t("connect.gemini.inside"), code: `/mcp auth ${NAME}` },
        docs: "https://github.com/google-gemini/gemini-cli/blob/main/docs/tools/mcp-server.md",
      },
      {
        id: "windsurf",
        name: "Windsurf",
        steps: [
          {
            text: t("connect.windsurf.open"),
            file: "~/.codeium/windsurf/mcp_config.json",
            code: json({ mcpServers: { [NAME]: { serverUrl: url } } }),
          },
        ],
        signIn: { text: t("connect.windsurf.signIn") },
        docs: "https://docs.windsurf.com/windsurf/cascade/mcp",
      },
      {
        id: "opencode",
        name: "opencode",
        steps: [
          {
            text: t("connect.opencode.add"),
            file: "opencode.json",
            code: json({ $schema: "https://opencode.ai/config.json", mcp: { [NAME]: { type: "remote", url } } }),
          },
        ],
        signIn: { text: t("connect.signIn"), code: `opencode mcp auth ${NAME}` },
        docs: "https://opencode.ai/docs/mcp-servers/",
      },
      {
        id: "other",
        name: t("connect.other"),
        steps: [
          { text: t("connect.other.http"), code: url },
          {
            text: t("connect.other.stdio"),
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
    navigate(`/connect/${id}`, { replace: true });
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast(t("connect.copied"), { icon: "copy" });
    } catch {
      prompt(t("connect.copyThis"), text);
    }
  }

</script>

{#snippet code(text: string, file?: string)}
  {#if file}
    <div class="file">
      <div class="fh">
        <span class="truncate mono">{file}</span>
        {@render copyButton(text)}
      </div>
      <pre><code>{text}</code></pre>
    </div>
  {:else}
    <!-- A command or a URL: wrapped, so it reads on a phone. -->
    <div class="line">
      <pre><code>{text}</code></pre>
      {@render copyButton(text)}
    </div>
  {/if}
{/snippet}

{#snippet copyButton(text: string)}
  <button type="button" class="icon-btn small" aria-label={t("common.copy")} title={t("common.copy")} onclick={() => copy(text)}
    ><Icon name="copy" size={14} /></button
  >
{/snippet}

<PageBar title={t("nav.connect")} />

<div class="wrap">
  <p class="muted">
    {t("connect.intro")}
    <a href="/settings" class="link">{t("nav.settings")}</a>.
  </p>

  {#if error}
    <p class="error">{error}</p>
  {:else if !mcp}
    <p class="dim">{t("common.loading")}</p>
  {:else if !mcp.url || !current}
    <div class="card">
      <h2>{t("connect.off")}</h2>
      <p class="muted">{t("connect.offHint")} <code>SPECOLA_OIDC_ISSUER</code>.</p>
    </div>
  {:else}
    <section class="card">
      <h2>{t("connect.url")}</h2>
      {@render code(mcp.url)}
      <p class="dim small">{mcp.mode === "oauth" ? t("connect.oauth") : t("connect.dev")}</p>
    </section>

    <div class="clients" role="tablist" aria-label={t("connect.agent")}>
      {#each list as g (g.id)}
        <button type="button" role="tab" aria-selected={g.id === current.id} class:on={g.id === current.id} onclick={() => choose(g.id)}
          >{g.name}</button
        >
      {/each}
    </div>

    <div class="card" role="tabpanel" aria-label={current.name}>
      {#if current.install}
        <a href={current.install.href} class="btn primary install">{current.install.label}</a>
      {/if}
      <ol>
        {#each current.steps as s, i (i)}
          <li>
            {s.text}
            {#if s.code}{@render code(s.code, s.file)}{/if}
          </li>
        {/each}
        {#if current.signIn && mcp.mode === "oauth"}
          <li>
            {current.signIn.text}
            {#if current.signIn.code}{@render code(current.signIn.code)}{/if}
          </li>
        {/if}
        <li>{t("connect.try")}</li>
      </ol>
      <p class="dim small">
        {t("connect.docsHint")}
        <a href={current.docs} target="_blank" rel="noopener noreferrer" class="link">{t("connect.docs", { name: current.name })}</a>.
      </p>
    </div>
  {/if}
</div>

<style>
  .wrap {
    inline-size: 100%;
    max-inline-size: 760px;
    margin-inline: auto;
    padding-block: 20px 80px;
    padding-inline: 24px;
    display: grid;
    gap: 16px;
    align-content: start;
  }
  .card {
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--raise);
    padding: 18px;
    display: grid;
    gap: 10px;
  }
  h2 {
    font-size: var(--fs);
    font-weight: 600;
  }
  .small {
    font-size: var(--fs-xs);
    line-height: 1.5;
  }
  .clients {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .clients button {
    padding-block: 6px;
    padding-inline: 12px;
    border-radius: var(--radius);
    border: 1px solid var(--line-2);
    color: var(--mu);
    font-size: var(--fs-sm);
    transition:
      color var(--fast),
      border-color var(--fast),
      background var(--fast);
  }
  .clients button:hover {
    color: var(--tx);
    border-color: var(--ctl);
  }
  .clients button.on {
    color: var(--tx);
    border-color: var(--ac);
    background: var(--ac-a);
  }
  .install {
    justify-self: start;
  }
  ol {
    margin: 0;
    padding-inline-start: 20px;
    display: grid;
    gap: 14px;
    font-size: var(--fs-sm);
  }
  li::marker {
    color: var(--mu-2);
  }
  .file,
  .line {
    margin-block-start: 8px;
    border: 1px solid var(--line-2);
    border-radius: var(--radius);
    background: var(--bg);
    overflow: hidden;
  }
  .fh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding-block: 4px;
    padding-inline: 12px 4px;
    border-block-end: 1px solid var(--line);
    color: var(--mu-2);
  }
  pre {
    margin: 0;
    padding-block: 10px;
    padding-inline: 12px;
    overflow-x: auto;
    font-size: 13px;
    line-height: 1.55;
  }
  .line {
    display: flex;
    align-items: flex-start;
    gap: 4px;
    padding-inline-end: 4px;
  }
  .line pre {
    flex: 1;
    min-inline-size: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .icon-btn.small {
    inline-size: 28px;
    block-size: 28px;
    margin-block-start: 4px;
  }
  @media (max-width: 860px) {
    .wrap {
      padding-inline: 14px;
    }
  }
</style>
