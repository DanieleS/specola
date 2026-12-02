<script lang="ts">
  // Changing a name in place: Enter or leaving keeps it, Escape doesn't.
  import { onMount, untrack } from "svelte";
  import { t } from "../i18n.svelte";

  let { name, onsubmit }: { name: string; onsubmit: (name: string | null) => void } = $props();
  let value = $state(untrack(() => name));
  let input = $state<HTMLInputElement>();
  let done = false;

  onMount(() => {
    input?.focus();
    input?.select();
  });

  function finish(keep: boolean) {
    if (done) return;
    done = true;
    onsubmit(keep ? value : null);
  }
</script>

<input
  bind:this={input}
  bind:value
  class="rename"
  aria-label={t("gallery.newName")}
  maxlength="200"
  onclick={(e) => e.stopPropagation()}
  onkeydown={(e) => {
    e.stopPropagation();
    if (e.key === "Enter") finish(true);
    if (e.key === "Escape") finish(false);
  }}
  onblur={() => finish(true)}
/>

<style>
  .rename {
    inline-size: 100%;
    min-inline-size: 0;
    font: inherit;
    font-weight: 500;
    background: var(--raise);
    border: 1px solid var(--ac);
    border-radius: 5px;
    padding-block: 1px;
    padding-inline: 5px;
    outline: none;
  }
</style>
