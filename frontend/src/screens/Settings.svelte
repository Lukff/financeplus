<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { theme } from "$lib/theme.svelte";
  import { THEME_PREFERENCES, type ThemePreference } from "$lib/theme";
  import BackupList from "./BackupList.svelte";
  import HolidaySettings from "./HolidaySettings.svelte";

  const labels: Record<ThemePreference, () => string> = {
    light: () => m.settings_theme_light(),
    dark: () => m.settings_theme_dark(),
    system: () => m.settings_theme_system(),
  };
</script>

<section class="screen">
  <h1 class="text-title-1">{m.nav_settings()}</h1>

  <div class="col">
  <div class="fp-card block">
    <div class="head">
      <h2 class="text-title-3" id="theme-title">{m.settings_theme_title()}</h2>
      <p class="hint">{m.settings_theme_hint()}</p>
    </div>
    <div class="fp-segment choice" role="group" aria-labelledby="theme-title">
      {#each THEME_PREFERENCES as option (option)}
        <button type="button" aria-pressed={theme.preference === option} onclick={() => theme.set(option)}>
          {labels[option]()}
        </button>
      {/each}
    </div>
  </div>

  <div class="fp-card block">
    <div class="head">
      <h2 class="text-title-3">{m.sync_title()}</h2>
      <p class="hint">{m.settings_sync_hint()}</p>
    </div>
    <div>
      <a class="fp-btn fp-btn--secondary" href="#/sincronizacao" data-testid="settings-sync-link">{m.settings_sync_open()}</a>
    </div>
  </div>

  <BackupList />
  </div>

  <div class="col">
    <HolidaySettings />
  </div>
</section>

<style>
  /* One column on narrow windows; on wide ones the long holidays card sits beside the short ones. */
  .screen {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-6);
    align-items: start;
    max-width: 1100px;
  }
  .screen h1 {
    grid-column: 1 / -1;
  }
  .col {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
    min-width: 0;
  }
  @media (min-width: 1000px) {
    .screen {
      grid-template-columns: minmax(340px, 1fr) minmax(420px, 1.3fr);
    }
  }
  h1,
  h2,
  p {
    margin: 0;
  }
  .block {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .hint {
    color: var(--ink-muted);
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
</style>
