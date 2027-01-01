<script lang="ts">
  import X from "@lucide/svelte/icons/x";
  import { onMount, tick } from "svelte";
  import appIcon from "../desktop/assets/32x32.png";
  import { listen } from "./lib/desktop";
  import Toolbar from "./components/Toolbar.svelte";
  import TitleBar from "./components/TitleBar.svelte";
  import ReminderList from "./components/ReminderList.svelte";
  import EisenhowerMatrix from "./components/EisenhowerMatrix.svelte";
  import WindowControls from "./components/WindowControls.svelte";
  import { api, type Reminder, type View } from "./lib/api";
  import { startClock } from "./lib/clock.svelte";
  import { loadLocale, t } from "./lib/i18n.svelte";
  import { store, initState } from "./lib/state.svelte";
  import { applyBackdrop, applyTheme } from "./lib/theme";

  const viewId = $props.id();
  const views = ["active", "inactive", "matrix"] as const;
  let content: HTMLElement;
  let transferDialog: HTMLDialogElement;
  let transferPending = false;
  let transferMessage = $state("");
  let query = $state("");
  let view = $state<View>("active");
  let appName = $state("");

  // The shared clock keeps relative labels and the matrix's urgency true while
  // the window stays open. It lives and dies with the main window.
  onMount(startClock);

  onMount(async () => {
    const s = await api.getSettings();
    applyTheme(s.theme, s.accent);
    // The system material behind the window decides whether the app paints
    // translucent layers or solid ones. Asked before the window is revealed,
    // so the first frame is already the final look.
    applyBackdrop(await api.windowBackdrop().catch(() => false));
    // The display name for the title strip. It comes from app metadata, not
    // from a locale file, so it is fetched before the window is revealed.
    appName = await api.appName().catch(() => "");
    await loadLocale(s.language);
    await initState();
    listen("settings-changed", async () => {
      const settings = await api.getSettings();
      applyTheme(settings.theme, settings.accent);
      applyBackdrop(await api.windowBackdrop().catch(() => false));
      await loadLocale(settings.language);
    });
    // The window is created hidden; reveal it only once the
    // theme, language and data are in place, so the first frame is final.
    await tick();
    void api.mainWindowReady();
  });

  function reportError(error: unknown) {
    alert(t("msg.action_failed", { err: String(error) }));
  }

  function openSettings() {
    void api.openSettings().catch(reportError);
  }

  function openNew() {
    void api.openEditor().catch(reportError);
  }

  function openEdit(r: Reminder) {
    void api.openEditor(r).catch(reportError);
  }

  // Duplicate: open the editor pre-filled as a NEW reminder with a fresh id,
  // so the user can tweak date/time before saving the copy.
  function openDuplicate(r: Reminder) {
    void api.openEditor(r, true).catch(reportError);
  }

  async function reportTransfer(
    transfer: () => Promise<number | null>,
    successKey: string,
    errorKey: string,
  ) {
    if (transferPending || transferDialog.open) return;

    transferPending = true;
    try {
      const n = await transfer();
      if (n === null) return;
      transferMessage = t(successKey, { n });
    } catch (error) {
      transferMessage = t(errorKey, { err: String(error) });
    } finally {
      transferPending = false;
    }

    await tick();
    if (!transferDialog.open) transferDialog.showModal();
  }

  const searched = $derived.by(() => {
    const q = query.trim().toLowerCase();

    if (!q) return store.reminders;

    return store.reminders.filter(
      (r) =>
        r.title.toLowerCase().includes(q) || r.note.toLowerCase().includes(q),
    );
  });

  const active = $derived(searched.filter((r) => !r.completed && r.enabled));
  const inactive = $derived(searched.filter((r) => r.completed || !r.enabled));
  const listed = $derived(view === "inactive" ? inactive : active);
  const searching = $derived(query.trim().length > 0);
  const status = $derived(!store.loaded ? t("a11y.loading") :
    searching ? (listed.length ? t("a11y.results", { n: listed.length }) : t("list.no_match")) :
    listed.length === 0 ? t(view === "inactive" ? "list.empty_inactive" : "list.empty_title") : "");

  $effect.pre(() => {
    const reminders = listed;
    const focused = document.activeElement;
    const row = focused?.closest<HTMLElement>("[data-reminder-id]");
    const id = row?.dataset.reminderId;
    if (!id || !content?.contains(row)) return;

    // A refreshed row may disappear or move to a different matrix quadrant.
    void tick().then(() => {
      if (focused?.isConnected || document.activeElement !== document.body) return;
      if (reminders.some((reminder) => reminder.id === id)) {
        const replacement = content.querySelector<HTMLButtonElement>(`[data-reminder-id="${CSS.escape(id)}"] .q-item-btn`);
        if (replacement) {
          replacement.focus();
          return;
        }
      }
      content.querySelector<HTMLElement>('[role="tabpanel"]:not([hidden])')?.focus();
    });
  });
</script>

<svelte:head><title>{appName}</title></svelte:head>

{#snippet captionControls()}
  <WindowControls />
{/snippet}

<!-- The app paints the frame and uses its empty space to move the window. -->
<div class="frame" data-window-drag>
  <div class="card">
    <TitleBar name={appName} bind:view {viewId} windowControls={captionControls} />
    <Toolbar
      bind:query
      onNew={openNew}
      onSettings={openSettings}
      onImport={() => reportTransfer(api.importReminders, "msg.imported", "msg.import_failed")}
      onExport={() => reportTransfer(api.exportReminders, "msg.exported", "msg.export_failed")}
    />
    <div class="sr-only" role="status">{status}</div>
    <main bind:this={content} class={["content", { matrix: view === "matrix" }]} data-window-no-drag>
      {#each views as tab (tab)}
        <div
          id={`${viewId}-panel-${tab}`}
          class="view-panel"
          role="tabpanel"
          aria-labelledby={`${viewId}-tab-${tab}`}
          aria-busy={!store.loaded}
          tabindex="0"
          hidden={view !== tab}
        >
          {#if view === tab}
            {#if tab === "matrix"}
              <EisenhowerMatrix reminders={active} loading={!store.loaded} {searching} onEdit={openEdit} />
            {:else}
              <ReminderList
                reminders={listed}
                loading={!store.loaded}
                grouped={tab === "inactive"}
                {searching}
                onEdit={openEdit}
                onDuplicate={openDuplicate}
              />
            {/if}
          {/if}
        </div>
      {/each}
    </main>
  </div>
</div>

<dialog
  class="transfer-notice"
  bind:this={transferDialog}
  aria-labelledby={`${viewId}-notice-title`}
  aria-describedby={`${viewId}-notice-message`}
>
  <header class="notice-header">
    <img src={appIcon} width="16" height="16" alt="" />
    <h2 id={`${viewId}-notice-title`}>{appName}</h2>
    <button class="icon close notice-close" type="button" aria-label={t("window.close")}
      title={t("window.close")} onclick={() => transferDialog.close()}>
      <X size={16} aria-hidden="true" />
    </button>
  </header>
  <p class="notice-message" id={`${viewId}-notice-message`}>{transferMessage}</p>
  <form class="notice-actions" method="dialog">
    <button type="submit" class="primary">{t("window.close")}</button>
  </form>
</dialog>

<style>
  .transfer-notice {
    width: min(420px, calc(100% - 32px));
    max-height: calc(100% - 32px);
    padding: 0;
    overflow: auto;
    background: var(--panel);
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
  }

  .transfer-notice::backdrop {
    background: var(--shadow-color);
  }

  .notice-header {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding-inline: 8px 2px;
    background: var(--bg);
    border-block-end: 1px solid var(--border);
  }

  .notice-header img {
    flex: none;
  }

  .notice-header h2 {
    flex: 1;
    min-width: 0;
    margin: 0;
    overflow: hidden;
    font-size: 13px;
    font-weight: 400;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .notice-close {
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--muted);
    cursor: default;
  }

  .notice-message {
    margin: 16px 16px 20px;
    line-height: 1.45;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
  }

  .notice-actions {
    display: flex;
    justify-content: flex-end;
    padding: 0 16px 16px;
  }

  /* The gutter shows the window's own background, the card is the app. With
     the system material behind the window the gutter is transparent, so the
     window's edge is the material itself. */
  .frame {
    height: 100vh;
    padding: 6px;
    background: var(--frame-bg);
  }

  .card {
    display: flex;
    flex-direction: column;
    height: 100%;
    /* Clips the toolbar's corners into the card's radius. */
    overflow: hidden;
    background: var(--card-bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .content {
    flex: 1;
    overflow-y: auto;
    padding: 12px 14px 20px;
  }

  /* The matrix owns the full height so the four quadrants share it evenly. */
  .content.matrix .view-panel { height: 100%; }

  .content.matrix {
    overflow: hidden;
    padding-bottom: 12px;
  }
</style>

