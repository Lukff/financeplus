<script lang="ts">
  import { AppService, UpdateService } from "$bindings";
  import type { BuildInfo, UpdateStatus } from "$bindings";
  import PageHead from "$lib/components/PageHead.svelte";
  import ProfileLookPicker from "$lib/components/ProfileLookPicker.svelte";
  import { ledgerState } from "$lib/ledger.svelte";
  import PageTabs from "$lib/components/PageTabs.svelte";
  import { router } from "$lib/router.svelte";
  import { tabParam } from "$lib/routes";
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
  import Switch from "$lib/components/Switch.svelte";
  import { errorMessage } from "$lib/errors";
  import { logFailure } from "$lib/logFailure";
  import { toasts } from "$lib/toasts.svelte";
  import { openRelease } from "$lib/updates";
  import { textSize } from "$lib/textSize.svelte";
  import { TEXT_SIZES, type TextSize } from "$lib/textSize";

  interface Props {
    /** Set by the start screen: only the computer's settings show, with this way back. */
    onback?: () => void;
  }
  let { onback }: Props = $props();
  const computerOnly = $derived(onback !== undefined);

  const tab = $derived(computerOnly || tabParam(router.path) === "computador" ? "computer" : "profile");
  const tabs = $derived([
    { id: "profile", label: m.settings_tab_profile(), path: "/configuracoes" },
    { id: "computer", label: m.settings_tab_computer(), path: "/configuracoes?aba=computador" },
  ]);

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

  let checking = $state(false);
  let latest = $state<UpdateStatus | null>(null);
  let checkError = $state("");
  async function checkNow() {
    checking = true;
    latest = null;
    checkError = "";
    try {
      latest = await UpdateService.Check();
    } catch (error) {
      checkError = errorMessage(error);
    } finally {
      checking = false;
    }
  }
  // A choice of this computer, not of the ledger; null until the shell answers.
  let onOpen = $state<boolean | null>(null);
  $effect(() => {
    void UpdateService.OnOpen()
      .then((on) => (onOpen = on))
      .catch(logFailure);
  });
  async function setOnOpen(on: boolean) {
    onOpen = on;
    try {
      await UpdateService.SetOnOpen(on);
    } catch (error) {
      onOpen = !on;
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  // The build the app is running; the card shows nothing until the shell answers.
  let build = $state<BuildInfo | null>(null);
  $effect(() => {
    void AppService.Build().then((b) => (build = b));
  });

  const localeLabels: Record<AppLocale, string> = {
    "pt-BR": "Português (Brasil)",
    en: "English",
  };
  const sizeLabels: Record<TextSize, () => string> = {
    small: () => m.settings_text_size_small(),
    medium: () => m.settings_text_size_medium(),
    large: () => m.settings_text_size_large(),
  };
  const localeOptions = APP_LOCALES.map((o) => ({ value: o, label: localeLabels[o] }));
</script>

<section class="fp-screen">
  <PageHead
    title={computerOnly ? m.settings_tab_computer() : m.nav_settings()}
    back={onback && { to: m.picker_back_to(), label: m.settings_back_to_picker(), onclick: onback }}
  />
  {#if !computerOnly}
    <PageTabs {tabs} current={tab} label={m.settings_tabs_label()} id="settings" />
  {/if}

  <div
    class="fp-screen"
    role={computerOnly ? undefined : "tabpanel"}
    id="settings-panel"
    aria-labelledby={computerOnly ? undefined : `settings-tab-${tab}`}
  >
    {#if tab === "profile"}
      <div class="fp-card fp-stack" data-testid="settings-look">
        <div class="head">
          <h2 class="text-title-3">{m.settings_look_title()}</h2>
          <p class="hint">{m.settings_look_hint()}</p>
        </div>
        <ProfileLookPicker
          color={ledgerState.current?.color}
          icon={ledgerState.current?.icon}
          onchange={(look) =>
            ledgerState.setLook(look).catch((error) => toasts.push({ title: errorMessage(error), tone: "error" }))}
        />
      </div>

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

      <div class="fp-card fp-stack" data-testid="settings-profile-locale">
        <div class="head">
          <h2 class="text-title-3" id="profile-locale-title">{m.settings_locale_title()}</h2>
          <p class="hint">{m.settings_profile_locale_hint()}</p>
        </div>
        <Switch
          label={m.settings_profile_locale_switch()}
          checked={locale.profile !== null}
          onchange={(on) => locale.setProfile(on ? locale.computer : null)}
        />
        {#if locale.profile}
          <Segment
            labelledby="profile-locale-title"
            value={locale.profile}
            options={localeOptions}
            onchange={(v) => locale.setProfile(v as AppLocale)}
          />
        {/if}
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
          <Button variant="secondary" size="sm" onclick={() => (shortcutsOpen = true)}
            >{m.settings_shortcuts_open()}</Button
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
    {:else}
      <div class="fp-card fp-stack" data-testid="settings-text-size">
        <div class="head">
          <h2 class="text-title-3" id="text-size-title">{m.settings_text_size_title()}</h2>
          <p class="hint">{m.settings_text_size_hint()}</p>
        </div>
        <Segment
          labelledby="text-size-title"
          value={textSize.current}
          options={TEXT_SIZES.map((o) => ({ value: o, label: sizeLabels[o]() }))}
          onchange={(v) => textSize.set(v as TextSize)}
        />
      </div>

      <div class="fp-card fp-stack" data-testid="settings-locale">
        <div class="head">
          <h2 class="text-title-3" id="locale-title">{m.settings_locale_title()}</h2>
          <p class="hint">{m.settings_locale_hint()}</p>
        </div>
        <Segment
          labelledby="locale-title"
          value={locale.computer}
          options={localeOptions}
          onchange={(v) => locale.setComputer(v as AppLocale)}
        />
      </div>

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
          <!-- The result stays in the page while empty, so a screen reader announces what arrives. -->
          <div class="head">
            <div class="fp-row">
              <Button variant="secondary" disabled={checking} onclick={checkNow}>
                {checking ? m.update_checking() : m.update_check_action()}
              </Button>
              {#if latest?.newer}
                {@const version = latest.version}
                <Button onclick={() => openRelease(version)}>{m.update_open_page()}</Button>
              {/if}
            </div>
            <p class={checkError ? "fp-hint fp-hint--error" : "hint"} role="status" data-testid="update-result">
              {#if latest}
                {latest.newer ? m.update_available({ version: latest.version }) : m.update_current()}
              {:else}
                {checkError}
              {/if}
            </p>
          </div>
          {#if onOpen !== null}
            <Switch
              label={m.update_on_open_label()}
              description={m.update_on_open_description()}
              checked={onOpen}
              onchange={setOnOpen}
            />
          {/if}
        </div>
      {/if}
    {/if}
  </div>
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
