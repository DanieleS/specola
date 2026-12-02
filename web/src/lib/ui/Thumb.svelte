<script lang="ts" module>
  // Muted colours white text reads well on (at least 4.5:1), for pages
  // without a thumbnail. A page always gets the same one.
  const COVERS = ["#3f5a8a", "#5b4a8a", "#7a4a6b", "#8a4f3f", "#6e5f22", "#3f6f52", "#2f6a73", "#4a5568"];
  export function coverColor(id: string): string {
    let h = 0;
    for (const c of id) h = (h * 31 + c.charCodeAt(0)) | 0;
    return COVERS[Math.abs(h) % COVERS.length];
  }
  export const thumbUrl = (id: string, hash: string) => `/api/pages/${encodeURIComponent(id)}/thumbnail?h=${encodeURIComponent(hash)}`;
</script>

<script lang="ts">
  // A page's picture in the gallery: its thumbnail, a cover made from its
  // name while it has none, or a shimmer while one is being taken.
  import { t } from "../i18n.svelte";

  let {
    id,
    name,
    thumb = "",
    version = 0,
    pending = false,
    small = false,
  }: { id: string; name: string; thumb?: string; version?: number; pending?: boolean; small?: boolean } = $props();

  let failed = $state(false);
  let loaded = $state(false);
  // A new hash is a new picture: show it as it loads.
  $effect(() => {
    void thumb;
    failed = false;
    loaded = false;
  });
  let initial = $derived([...name.trim()][0]?.toLocaleUpperCase() ?? "·");
</script>

{#if pending}
  <div class="shim" class:small aria-hidden="true">{small ? "" : t("thumb.pending")}</div>
{:else if thumb && !failed}
  <img
    class:small
    class:loaded
    src={thumbUrl(id, thumb)}
    alt=""
    loading="lazy"
    decoding="async"
    draggable="false"
    onload={() => (loaded = true)}
    onerror={() => (failed = true)}
  />
{:else}
  <div class="cover" class:small style:--c={coverColor(id)} aria-hidden="true">
    {#if !small && version}<span class="v mono">v{version}</span>{/if}
    <b>{initial}</b>
    {#if !small}<span class="n" dir="auto">{name}</span>{/if}
  </div>
{/if}

<style>
  img,
  .cover,
  .shim {
    position: absolute;
    inset: 0;
    inline-size: 100%;
    block-size: 100%;
  }
  img {
    object-fit: cover;
    object-position: top center;
    opacity: 0;
    filter: blur(4px);
    transition:
      opacity 0.4s var(--ease),
      filter 0.5s var(--ease);
    background: var(--raise-2);
  }
  img.loaded {
    opacity: 1;
    filter: none;
  }
  .cover {
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    padding-block: 12px;
    padding-inline: 14px;
    color: #fff;
    background: linear-gradient(160deg, color-mix(in srgb, var(--c) 80%, #fff), var(--c));
    overflow: hidden;
  }
  .cover b {
    font-size: 38px;
    font-weight: 700;
    line-height: 1;
    letter-spacing: -0.03em;
    opacity: 0.92;
  }
  .cover .n {
    font-size: var(--fs-xs);
    opacity: 0.85;
    margin-block-start: 6px;
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cover .v {
    position: absolute;
    inset-block-start: 9px;
    inset-inline-start: 12px;
    opacity: 0.75;
  }
  .cover.small {
    padding: 0;
    justify-content: center;
    align-items: center;
  }
  .cover.small b {
    font-size: 11px;
  }
  .shim {
    display: grid;
    place-items: center;
    color: var(--mu-2);
    font-size: var(--fs-xs);
    background: linear-gradient(100deg, var(--raise) 30%, var(--raise-2) 50%, var(--raise) 70%);
    background-size: 300% 100%;
    animation: shim 1.3s linear infinite;
  }
  @keyframes shim {
    from {
      background-position: 100% 0;
    }
    to {
      background-position: 0 0;
    }
  }
</style>
