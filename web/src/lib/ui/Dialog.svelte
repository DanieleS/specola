<script lang="ts">
  // A modal dialog: a title, a close button, the content, and actions at the
  // bottom. Escape and a click outside close it (unless locked, while
  // something runs); focus moves into it and back where it was.
  import { onMount, type Snippet } from "svelte";
  import { t } from "../i18n.svelte";
  import Icon from "./Icon.svelte";

  let {
    title,
    onclose,
    locked = false,
    wide = false,
    role = "dialog",
    children,
    footer,
    attrs = {},
  }: {
    title: string;
    onclose: () => void;
    /** Can't be closed now (something is running). */
    locked?: boolean;
    wide?: boolean;
    role?: "dialog" | "alertdialog";
    children: Snippet;
    footer?: Snippet;
    attrs?: Record<string, string | boolean>;
  } = $props();

  let box = $state<HTMLDivElement>();
  const id = `dlg-${Math.random().toString(36).slice(2, 8)}`;

  onMount(() => {
    const before = document.activeElement as HTMLElement | null;
    const first = box?.querySelector<HTMLElement>("[autofocus], input:not([type=hidden]), select, textarea");
    (first ?? box)?.focus();
    return () => before?.focus?.();
  });

  function key(e: KeyboardEvent) {
    if (e.key === "Escape" && !locked) {
      e.stopPropagation();
      onclose();
    }
    if (e.key === "Tab" && box) {
      // Keep focus inside the dialog.
      const f = [...box.querySelectorAll<HTMLElement>("button, a[href], input, select, textarea, [tabindex]:not([tabindex='-1'])")].filter(
        (x) => !x.hasAttribute("disabled"),
      );
      if (!f.length) return;
      const [a, z] = [f[0], f[f.length - 1]];
      if (e.shiftKey && document.activeElement === a) {
        e.preventDefault();
        z.focus();
      } else if (!e.shiftKey && document.activeElement === z) {
        e.preventDefault();
        a.focus();
      }
    }
  }
</script>

<div class="scrim" role="presentation" onclick={() => !locked && onclose()}></div>
<div
  bind:this={box}
  class="dialog"
  class:wide
  {role}
  aria-modal="true"
  aria-labelledby={id}
  tabindex="-1"
  onkeydown={key}
  {...attrs}
>
  <header>
    <h2 {id}>{title}</h2>
    <button class="icon-btn" aria-label={t("common.close")} disabled={locked} onclick={onclose}><Icon name="close" /></button>
  </header>
  <div class="body">{@render children()}</div>
  {#if footer}<footer>{@render footer()}</footer>{/if}
</div>

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 70;
    background: var(--scrim);
    animation: fade 0.18s;
  }
  .dialog {
    position: fixed;
    z-index: 71;
    inset-block-start: 50%;
    inset-inline-start: 50%;
    translate: -50% -50%;
    inline-size: min(520px, calc(100% - 24px));
    max-block-size: calc(100% - 40px);
    display: flex;
    flex-direction: column;
    background: var(--raise);
    border: 1px solid var(--line-2);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    animation: in 0.26s var(--spring);
  }
  :global([dir="rtl"]) .dialog {
    translate: 50% -50%;
  }
  .dialog.wide {
    inline-size: min(680px, calc(100% - 24px));
  }
  .dialog:focus {
    outline: none;
  }
  header {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-block: 14px 8px;
    padding-inline: 18px 12px;
  }
  h2 {
    flex: 1;
    min-inline-size: 0;
    font-size: var(--fs-lg);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .body {
    padding-block: 4px 16px;
    padding-inline: 18px;
    overflow-y: auto;
    display: grid;
    gap: 12px;
    font-size: var(--fs-sm);
  }
  footer {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 10px;
    padding-block: 12px;
    padding-inline: 18px;
    border-block-start: 1px solid var(--line-2);
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @keyframes in {
    from {
      opacity: 0;
      scale: 0.97;
    }
  }
</style>
