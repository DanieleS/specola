<script lang="ts">
  // Who else sees an item, the same way everywhere: people (and how many),
  // a public link (and its views), or whose it is when it isn't yours.
  // Nothing at all when only you see it.
  import { fmtList, fmtNumber, t } from "../i18n.svelte";
  import Icon from "./Icon.svelte";

  let {
    people = 0,
    peopleNames = [],
    isPublic = false,
    linkViews = 0,
    owner = "",
    compact = false,
  }: {
    people?: number;
    peopleNames?: string[];
    isPublic?: boolean;
    linkViews?: number;
    owner?: string;
    compact?: boolean;
  } = $props();

  let names = $derived(
    peopleNames.length < people ? [...peopleNames, t("share.andOthers", { n: people - peopleNames.length })] : peopleNames,
  );
</script>

{#if owner}
  <span class="sum from" title={t("share.from", { name: owner })}>
    <span class="ava" aria-hidden="true">{[...owner][0]?.toUpperCase()}</span>
    {#if !compact}<span class="truncate" dir="auto">{owner}</span>{:else}<span class="sr-only">{t("share.from", { name: owner })}</span>{/if}
  </span>
{:else if people || isPublic}
  <span class="sum mono">
    {#if people}
      <span title={t("share.visibleTo", { names: fmtList(names) })}
        ><Icon name="people" size={13} stroke={2} /><span aria-hidden="true">{people}</span><span class="sr-only"
          >{t("share.people", { n: people })}</span
        ></span
      >
    {/if}
    {#if isPublic}
      <span class="lk" title={t("share.publicViews", { n: linkViews, views: fmtNumber(linkViews) })}
        ><Icon name="globe" size={13} stroke={2} /><span aria-hidden="true">{fmtNumber(linkViews)}</span><span class="sr-only"
          >{t("share.publicViews", { n: linkViews, views: fmtNumber(linkViews) })}</span
        ></span
      >
    {/if}
  </span>
{/if}

<style>
  .sum {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    white-space: nowrap;
    color: var(--mu);
    min-inline-size: 0;
  }
  .sum > span {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }
  .lk {
    color: var(--ac);
  }
  .from {
    gap: 5px;
    font-size: var(--fs-xs);
  }
  .ava {
    inline-size: 16px;
    block-size: 16px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--raise-2);
    color: var(--tx);
    font-size: 9px;
    font-weight: 600;
    flex: none;
  }
</style>
