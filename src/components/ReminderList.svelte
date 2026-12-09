<script lang="ts">
  import ReminderRow from "./ReminderRow.svelte";
  import { t } from "../lib/i18n.svelte";
  import BellOff from "@lucide/svelte/icons/bell-off";
  import type { Reminder } from "../lib/api";

  let {
    reminders,
    loading,
    searching = false,
    grouped = false,
    onEdit,
    onDuplicate,
  }: {
    reminders: Reminder[];
    loading: boolean;
    searching?: boolean;
    grouped?: boolean;
    onEdit: (r: Reminder) => void;
    onDuplicate: (r: Reminder) => void;
  } = $props();

  const disabled = $derived(grouped ? reminders.filter((r) => !r.enabled && !r.completed) : []);
  const completed = $derived(grouped ? reminders.filter((r) => r.completed) : []);
  const id = $props.id();
</script>

{#snippet rows(items: Reminder[])}
  <ul class="list" role="list">
    {#each items as r (r.id)}
      <ReminderRow {r} {grouped} onEdit={() => onEdit(r)} onDuplicate={() => onDuplicate(r)} />
    {/each}
  </ul>
{/snippet}

{#if loading}
  <div class="placeholder" aria-hidden="true">…</div>
{:else if reminders.length === 0}
  <div class="placeholder">
    <div class="big"><BellOff size={40} strokeWidth={1.5} aria-hidden="true" /></div>
    <div class="title">{t(searching ? "list.no_match" : grouped ? "list.empty_inactive" : "list.empty_title")}</div>
    {#if !searching && !grouped}<div class="hint">{t("list.empty_hint")}</div>{/if}
  </div>
{:else if grouped}
  {#if disabled.length}
    <section class="group" aria-labelledby={`${id}-disabled`}>
      <h2 id={`${id}-disabled`}>{t("list.disabled_group")}</h2>
      {@render rows(disabled)}
    </section>
  {/if}
  {#if completed.length}
    <section class="group" aria-labelledby={`${id}-completed`}>
      <h2 id={`${id}-completed`}>{t("list.completed_group")}</h2>
      {@render rows(completed)}
    </section>
  {/if}
{:else}
  {@render rows(reminders)}
{/if}

<style>
  .group + .group { margin-block-start: 20px; }

  h2 {
    margin: 0 0 8px;
    font-size: inherit;
    font-weight: 600;
  }

  .placeholder {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 6px;
    padding: 80px 20px;
    color: var(--muted);
    text-align: center;
  }

  .placeholder .big {
    color: var(--muted);
    line-height: 1;
  }

  .placeholder .title {
    font-size: 17px;
    font-weight: 600;
    color: var(--text);
  }

  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: 100%;
  }
</style>
