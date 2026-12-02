<script lang="ts">
  import { AppService } from "$bindings";
  import type { BuildInfo } from "$bindings";
  import PageHead from "$lib/components/PageHead.svelte";
  import { formatTimestampDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { theme } from "$lib/theme.svelte";
  import { THEME_PREFERENCES, type ThemePreference } from "$lib/theme";
  import { locale } from "$lib/locale.svelte";
  import { APP_LOCALES, type AppLocale } from "$lib/locale";
  import { contentWidth } from "$lib/contentWidth.svelte";
  import { CONTENT_WIDTHS, type ContentWidth } from "$lib/contentWidth";
  import BackupList from "./BackupList.svelte";
  import RateList from "./RateList.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import ShortcutEditor from "$lib/components/ShortcutEditor.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import { shortcuts, type ShortcutGroup } from "$lib/shortcuts.svelte";
  import { preferences } from "$lib/preferences.svelte";
  import { parseOverrides, PREF_SHORTCUTS, withKey, withoutOverride } from "$lib/shortcutKeys";

  const labels: Record<ThemePreference, () => string> = {
    light: () => m.settings_theme_light(),
    dark: () => m.settings_theme_dark(),
    system: () => m.settings_theme_system(),
  };

  const groupTitles: Record<ShortcutGroup, () => string> = {
    general: () => m.shortcuts_group_general(),
    navigation: () => m.shortcuts_group_navigation(),
  };
  const shortcutItems = $derived(
    (["general", "navigation"] as const).flatMap((group) =>
      shortcuts.list
        .filter((s) => s.group === group)
        .map((s) => ({
          id: s.id,
          label: s.label(),
          group,
          keys: s.keys,
          defaultKeys: s.defaultKeys,
          fixed: !!s.fixed,
        })),
    ),
  );
  const overrides = $derived(parseOverrides(preferences.get(PREF_SHORTCUTS)));
  let shortcutsOpen = $state(false);
  const changedCount = $derived(Object.keys(overrides).length);
  const defaults = $derived(shortcuts.list.map((s) => ({ id: s.id, keys: s.defaultKeys })));

  const widthLabels: Record<ContentWidth, () => string> = {
    centered: () => m.settings_width_centered(),
    full: () => m.settings_width_full(),
  };

  // The build the app is running; the card shows nothing until the shell answers.
  let build = $state<BuildInfo | null>(null);
  $effect(() => {
    void AppService.Build().then((b) => (build = b));
  });

  const localeLabels: Record<AppLocale, string> = {
    "pt-BR": "Português (Brasil)",
    en: "English",
  };
</script>

<section class="fp-screen">
  <PageHead title={m.nav_settings()} />

  <div class="fp-card fp-stack">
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

  <div class="fp-card fp-stack" data-testid="settings-width">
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

  <div class="fp-card fp-stack" data-testid="settings-locale">
    <div class="head">
      <h2 class="text-title-3" id="locale-title">{m.settings_locale_title()}</h2>
      <p class="hint">{m.settings_locale_hint()}</p>
    </div>
    <Segment
      labelledby="locale-title"
      value={locale.current}
      options={APP_LOCALES.map((o) => ({ value: o, label: localeLabels[o] }))}
      onchange={(v) => locale.set(v as AppLocale)}
    />
  </div>

  <div class="fp-card fp-stack">
    <div class="head">
      <h2 class="text-title-3">{m.sync_title()}</h2>
      <p class="hint">{m.settings_sync_hint()}</p>
    </div>
    <div>
      <a class="fp-btn fp-btn--secondary" href="#/sincronizacao" data-testid="settings-sync-link"
        >{m.settings_sync_open()}</a
      >
    </div>
  </div>

  <div class="fp-card fp-stack" data-testid="settings-shortcuts">
    <div class="head">
      <h2 class="text-title-3">{m.settings_shortcuts_title()}</h2>
      <p class="hint">
        {m.settings_shortcuts_summary({ count: shortcuts.list.length })}{#if changedCount > 0}
          · {changedCount === 1
            ? m.settings_shortcuts_changed_one()
            : m.settings_shortcuts_changed_other({ count: changedCount })}{/if}
      </p>
    </div>
    <div>
      <Button variant="secondary" size="sm" onclick={() => (shortcutsOpen = true)}>{m.settings_shortcuts_open()}</Button
      >
    </div>
  </div>

  <Dialog bind:open={shortcutsOpen} wide hideActions title={m.settings_shortcuts_title()}>
    <p class="hint">{m.settings_shortcuts_hint()}</p>
    <ShortcutEditor
      items={shortcutItems}
      groupTitle={(g) => groupTitles[g as ShortcutGroup]()}
      onchange={(id, spec, takeFrom) =>
        void preferences.set(PREF_SHORTCUTS, withKey(defaults, overrides, id, spec, takeFrom))}
      onreset={(id) => void preferences.set(PREF_SHORTCUTS, withoutOverride(overrides, id))}
      onresetall={() => void preferences.set(PREF_SHORTCUTS, "{}")}
      onrecording={(on) => (shortcuts.paused = on)}
    />
  </Dialog>

  <RateList />

  <BackupList />

  {#if build}
    <div class="fp-card fp-stack" data-testid="settings-about">
      <div class="head">
        <h2 class="text-title-3">{m.settings_about_title()}</h2>
        <p class="hint">
          {build.date
            ? m.settings_about_version_date({ version: build.version, date: formatTimestampDate(build.date) })
            : m.settings_about_version({ version: build.version })}
        </p>
      </div>
    </div>
  {/if}
</section>

<style>
  h2,
  p {
    margin: 0;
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
