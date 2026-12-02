<script lang="ts">
  import { t } from "../i18n.svelte";
  import Icon from "./Icon.svelte";
  import { dismiss, toasts } from "./toast.svelte";
</script>

<div class="toasts" role="status" aria-live="polite">
  {#each toasts as x (x.id)}
    <div class="toast" class:out={x.leaving} class:bad={x.tone === "bad"}>
      {#if x.icon}<Icon name={x.icon} size={15} />{/if}
      <span>{x.text}</span>
      {#if x.undo}
        <button
          class="undo"
          onclick={async () => {
            dismiss(x.id);
            await x.undo?.();
          }}>{t("common.undo")}</button
        >
      {/if}
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    inset-block-end: 18px;
    inset-inline: 0;
    z-index: 90;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    pointer-events: none;
    padding-inline: 12px;
  }
  .toast {
    pointer-events: auto;
    display: flex;
    align-items: center;
    gap: 10px;
    max-inline-size: min(520px, 100%);
    padding-block: 9px;
    padding-inline: 12px 10px;
    border-radius: 10px;
    background: var(--raise-2);
    border: 1px solid var(--line-2);
    box-shadow: var(--shadow);
    font-size: var(--fs-sm);
    animation: in 0.38s var(--spring);
  }
  .toast.bad {
    color: var(--bad);
  }
  .toast.out {
    animation: out 0.22s var(--ease) forwards;
  }
  .undo {
    color: var(--ac);
    font-weight: 500;
    padding-block: 2px;
    padding-inline: 6px;
    border-radius: 5px;
  }
  .undo:hover {
    background: var(--ac-a);
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translateY(14px) scale(0.96);
    }
  }
  @keyframes out {
    to {
      opacity: 0;
      transform: translateY(8px);
    }
  }
</style>
