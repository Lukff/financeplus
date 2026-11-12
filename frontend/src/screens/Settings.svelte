<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { theme } from "$lib/theme.svelte";
  import { THEME_PREFERENCES, type ThemePreference } from "$lib/theme";
  import { contentWidth } from "$lib/contentWidth.svelte";
  import { CONTENT_WIDTHS, type ContentWidth } from "$lib/contentWidth";
  import BackupList from "./BackupList.svelte";

  const labels: Record<ThemePreference, () => string> = {
    light: () => m.settings_theme_light(),
    dark: () => m.settings_theme_dark(),
    system: () => m.settings_theme_system(),
  };

  const widthLabels: Record<ContentWidth, () => string> = {
    centered: () => m.settings_width_centered(),
    full: () => m.settings_width_full(),
  };
</script>

<section class="screen">
  <h1 class="text-title-2 fp-page-title">{m.nav_settings()}</h1>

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

  <div class="fp-card block" data-testid="settings-width">
    <div class="head">
      <h2 class="text-title-3" id="width-title">{m.settings_width_title()}</h2>
      <p class="hint">{m.settings_width_hint()}</p>
    </div>
    <div class="fp-segment choice" role="group" aria-labelledby="width-title">
      {#each CONTENT_WIDTHS as option (option)}
        <button type="button" aria-pressed={contentWidth.width === option} onclick={() => contentWidth.set(option)}>
          {widthLabels[option]()}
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
</section>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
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
