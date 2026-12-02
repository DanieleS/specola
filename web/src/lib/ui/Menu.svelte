<script lang="ts" module>
  export type MenuItem =
    | {
        label: string;
        icon?: import("./Icon.svelte").IconName;
        kbd?: string;
        danger?: boolean;
        disabled?: boolean;
        /** A switch: shown on or off, and read as a checkbox. */
        checked?: boolean;
        href?: string;
        external?: boolean;
        run?: () => void;
        attrs?: Record<string, string>;
      }
    | "separator"
    | { heading: string };
</script>

<script lang="ts">
  // A menu that opens from a button: it sits below the button (above when
  // there is no room), aligned to its end edge, or its start edge with
  // align="start". Arrows move between items, Escape and a click elsewhere
  // close it, and focus goes back to the button.
  import { onMount, tick } from "svelte";
  import Icon from "./Icon.svelte";

  let {
    anchor,
    items,
    align = "end",
    label,
    onclose,
  }: {
    anchor: HTMLElement;
    items: MenuItem[];
    align?: "start" | "end";
    label?: string;
    onclose: () => void;
  } = $props();

  let el = $state<HTMLDivElement>();
  let pos = $state({ x: 0, y: 0, ready: false, up: false });

  function place() {
    if (!el) return;
    const r = anchor.getBoundingClientRect();
    const w = el.offsetWidth,
      h = el.offsetHeight;
    const rtl = getComputedStyle(anchor).direction === "rtl";
    const toStart = (align === "start") !== rtl;
    let x = toStart ? r.left : r.right - w;
    let y = r.bottom + 6;
    const up = y + h > innerHeight - 8 && r.top - h - 6 > 8;
    if (up) y = r.top - h - 6;
    x = Math.max(8, Math.min(x, innerWidth - w - 8));
    // As an offset from the start edge, which is the right one right to left.
    pos = { x: rtl ? innerWidth - x - w : x, y: Math.max(8, y), ready: true, up };
  }

  onMount(() => {
    // The anchor as it was opened from: the caller may drop it before this goes.
    const a = anchor;
    place();
    tick().then(() => (el?.querySelector('[role^="menuitem"]:not(:disabled)') as HTMLElement | null)?.focus());
    const down = (e: PointerEvent) => {
      const t = e.target as Node;
      if (!el?.contains(t) && !a.contains(t)) close(false);
    };
    addEventListener("pointerdown", down, true);
    addEventListener("resize", place);
    addEventListener("scroll", () => close(false), { capture: true, once: true });
    a.setAttribute("aria-expanded", "true");
    return () => {
      removeEventListener("pointerdown", down, true);
      removeEventListener("resize", place);
      a.setAttribute("aria-expanded", "false");
    };
  });

  function close(refocus = true) {
    const a = anchor;
    onclose();
    if (refocus) a?.focus();
  }

  function onkey(e: KeyboardEvent) {
    const all = [...(el?.querySelectorAll<HTMLElement>('[role^="menuitem"]:not(:disabled)') ?? [])];
    const i = all.indexOf(document.activeElement as HTMLElement);
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      all[(i + (e.key === "ArrowDown" ? 1 : -1) + all.length) % all.length]?.focus();
    } else if (e.key === "Home" || e.key === "End") {
      e.preventDefault();
      all[e.key === "Home" ? 0 : all.length - 1]?.focus();
    } else if (e.key === "Tab") {
      close(false);
    }
  }

  function pick(it: Exclude<MenuItem, "separator" | { heading: string }>) {
    if (it.disabled) return;
    if (it.checked === undefined) onclose();
    it.run?.();
  }
</script>

<div
  bind:this={el}
  class="menu"
  class:up={pos.up}
  role="menu"
  aria-label={label}
  tabindex="-1"
  style:--x="{pos.x}px"
  style:--y="{pos.y}px"
  style:visibility={pos.ready ? "visible" : "hidden"}
  onkeydown={onkey}
>
  {#each items as it, i (i)}
    {#if it === "separator"}
      <div class="sep" role="separator"></div>
    {:else if "heading" in it}
      <div class="heading">{it.heading}</div>
    {:else if it.href}
      <a
        class="item"
        class:danger={it.danger}
        role="menuitem"
        href={it.href}
        target={it.external ? "_blank" : undefined}
        rel={it.external ? "noopener noreferrer" : undefined}
        onclick={() => onclose()}
        {...it.attrs}
      >
        {#if it.icon}<Icon name={it.icon} size={15} />{/if}
        <span class="label">{it.label}</span>
        {#if it.kbd}<span class="kbd mono">{it.kbd}</span>{/if}
      </a>
    {:else}
      <button
        class="item"
        class:danger={it.danger}
        role={it.checked === undefined ? "menuitem" : "menuitemcheckbox"}
        aria-checked={it.checked === undefined ? undefined : it.checked}
        disabled={it.disabled}
        onclick={() => pick(it)}
        {...it.attrs}
      >
        {#if it.icon}<Icon name={it.icon} size={15} />{/if}
        <span class="label">{it.label}</span>
        {#if it.checked !== undefined}
          <span class="toggle" class:on={it.checked} aria-hidden="true"></span>
        {:else if it.kbd}<span class="kbd mono">{it.kbd}</span>{/if}
      </button>
    {/if}
  {/each}
</div>

<style>
  .menu {
    position: fixed;
    inset-inline-start: var(--x);
    inset-block-start: var(--y);
    z-index: 60;
    min-inline-size: 210px;
    max-inline-size: min(320px, calc(100vw - 16px));
    max-block-size: calc(100vh - 16px);
    overflow-y: auto;
    background: var(--raise-2);
    border: 1px solid var(--line-2);
    border-radius: 10px;
    padding: 5px;
    box-shadow: var(--shadow);
    transform-origin: top center;
    animation: in 0.16s var(--ease);
  }
  .menu.up {
    transform-origin: bottom center;
  }
  .menu:focus {
    outline: none;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 10px;
    inline-size: 100%;
    min-block-size: 32px;
    padding-block: 6px;
    padding-inline: 9px;
    border-radius: 7px;
    font-size: var(--fs-sm);
    color: var(--tx);
  }
  .item :global(.icon) {
    color: var(--mu);
  }
  .item:hover:not(:disabled),
  .item:focus-visible {
    background: color-mix(in srgb, var(--tx) 8%, transparent);
    outline: none;
  }
  .item:disabled {
    opacity: 0.45;
  }
  .item.danger,
  .item.danger :global(.icon) {
    color: var(--bad);
  }
  .label {
    flex: 1;
    min-inline-size: 0;
  }
  .kbd {
    color: var(--mu-2);
  }
  .sep {
    block-size: 1px;
    background: var(--line-2);
    margin-block: 5px;
    margin-inline: 3px;
  }
  .heading {
    padding-block: 6px 3px;
    padding-inline: 9px;
    font-size: var(--fs-xs);
    color: var(--mu-2);
  }
  .toggle {
    inline-size: 28px;
    block-size: 16px;
    border-radius: 99px;
    background: var(--line-2);
    position: relative;
    transition: background 0.2s;
    flex: none;
  }
  .toggle::after {
    content: "";
    position: absolute;
    inset-block-start: 2px;
    inset-inline-start: 2px;
    inline-size: 12px;
    block-size: 12px;
    border-radius: 50%;
    background: #fff;
    transition: transform 0.25s var(--spring);
  }
  .toggle.on {
    background: var(--ac);
  }
  .toggle.on::after {
    transform: translateX(12px);
  }
  :global([dir="rtl"]) .toggle.on::after {
    transform: translateX(-12px);
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: scale(0.96);
    }
  }
</style>
