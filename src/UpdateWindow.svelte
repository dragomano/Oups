<script lang="ts">
  import { onMount, tick } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import Download from "@lucide/svelte/icons/download";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import { api, type UpdateStatus } from "./lib/api";
  import { desktopWindow, listen } from "./lib/desktop";
  import { loadLocale, t } from "./lib/i18n.svelte";
  import { applyTheme } from "./lib/theme";

  let status = $state<UpdateStatus>();
  let localized = $state(false);
  let refreshId = 0;
  const busy = $derived(status && ["checking", "downloading", "restarting"].includes(status.state));
  const failed = $derived(status?.state.endsWith("_failed"));
  const canRestart = $derived(status?.state === "ready" || status?.state === "restart_failed");

  async function refresh() {
    const id = ++refreshId;
    const next = await api.getUpdateStatus();
    if (id === refreshId) status = next;
  }

  onMount(() => {
    const unlisten = listen("update-status-changed", () => void refresh());
    void (async () => {
      const settings = await api.getSettings();
      applyTheme(settings.theme, settings.accent);
      await loadLocale(settings.language);
      await refresh();
      localized = true;
      await tick();
      await api.mainWindowReady();
    })();
    return unlisten;
  });
</script>

<svelte:window onkeydown={(event) => { if (event.key === "Escape") void desktopWindow.Close(); }} />

{#if status && localized}
  <main class="update" aria-label={t("updates.title")}>
    <div class="message" role="status" aria-live="polite">
      <div class="status-icon" aria-hidden="true">
        {#if busy}
          <span class="spinner"><LoaderCircle size={24} /></span>
        {:else if failed}
          <CircleAlert size={24} />
        {:else if status.state === "available"}
          <Download size={24} />
        {:else}
          <Check size={24} />
        {/if}
      </div>
      <p>{t(`updates.${status.state}`, { version: status.version ?? "" })}</p>
    </div>

    <footer>
      {#if status.releaseURL && !busy}
        <button type="button" onclick={() => { if (status?.releaseURL) void api.openExternal(status.releaseURL); }}>
          {t("updates.open_release")}
        </button>
      {/if}
      <button type="button" onclick={() => void desktopWindow.Close()}>{t("window.close")}</button>
      {#if canRestart}
        <button type="button" class="primary" onclick={() => void api.updateAction("restart")}>{t("updates.restart")}</button>
      {:else if failed}
        <button type="button" class="primary" onclick={() => void api.updateAction("retry")}>{t("updates.retry")}</button>
      {/if}
    </footer>
  </main>
{/if}

<style>
  .update {
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 22px;
    min-height: 100dvh;
    padding: 26px;
    background: var(--panel);
  }

  .message { display: flex; align-items: center; gap: 14px; flex: 1; }
  .message p { margin: 0; font-size: 16px; line-height: 1.5; }
  .status-icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: var(--radius);
    background: var(--panel-2);
    color: var(--text);
  }

  .spinner { display: flex; animation: spin 1s linear infinite; }
  @keyframes spin { to { transform: rotate(1turn); } }
  @media (prefers-reduced-motion: reduce) { .spinner { animation: none; } }

  footer {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    border-top: 1px solid var(--border);
    padding-top: 16px;
  }
  footer button { min-height: 38px; }
</style>
