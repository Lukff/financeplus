<script lang="ts">
  import PageHead from "$lib/components/PageHead.svelte";
  import { m } from "$lib/paraglide/messages";
  import { theme } from "$lib/theme.svelte";
  import { THEME_PREFERENCES, type ThemePreference } from "$lib/theme";
  import { contentWidth } from "$lib/contentWidth.svelte";
  import { CONTENT_WIDTHS, type ContentWidth } from "$lib/contentWidth";
  import BackupList from "./BackupList.svelte";
  import Segment from "$lib/components/Segment.svelte";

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
  <PageHead title={m.nav_settings()} />

  <div class="fp-card block">
    <div class="head">
      <h2 class="text-title-3" id="theme-title">{m.settings_theme_title()}</h2>
      <p class="hint">{m.settings_theme_hint()}</p>
    </div>
    <Segment
      labelledby="theme-title"
      value={theme.preference}
      options={THEME_PREFERENCES.map((o) => ({ value: o, label: labels[o]() }))}
      onchange={(v) => theme.set(v as ThemePreference)}
    />
  </div>

  <div class="fp-card block" data-testid="settings-width">
    <div class="head">
      <h2 class="text-title-3" id="width-title">{m.settings_width_title()}</h2>
      <p class="hint">{m.settings_width_hint()}</p>
    </div>
    <Segment
      labelledby="width-title"
      value={contentWidth.width}
      options={CONTENT_WIDTHS.map((o) => ({ value: o, label: widthLabels[o]() }))}
      onchange={(v) => contentWidth.set(v as ContentWidth)}
    />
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
