<script lang="ts">
  // The bar at the top of a page of the app (settings, connect, publish):
  // the menu button on a phone, and the title.
  import type { Snippet } from "svelte";
  import { t } from "../i18n.svelte";
  import { library } from "../library.svelte";
  import Icon from "./Icon.svelte";

  let { title, children }: { title: string; children?: Snippet } = $props();
</script>

<div class="bar">
  <button class="icon-btn burger" aria-label={t("app.menu")} onclick={() => (library.navOpen = true)}><Icon name="menu" size={18} /></button>
  <h1>{title}</h1>
  <span class="sp"></span>
  {@render children?.()}
</div>

<style>
  .bar {
    position: sticky;
    inset-block-start: 0;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 8px;
    min-block-size: 56px;
    padding-inline: 24px;
    border-block-end: 1px solid var(--line);
    background: color-mix(in srgb, var(--bg) 88%, transparent);
    backdrop-filter: blur(10px);
  }
  h1 {
    font-size: var(--fs-lg);
    font-weight: 600;
  }
  .sp {
    flex: 1;
  }
  .burger {
    display: none;
  }
  @media (max-width: 860px) {
    .bar {
      padding-inline: 10px;
    }
    .burger {
      display: inline-grid;
    }
  }
</style>
