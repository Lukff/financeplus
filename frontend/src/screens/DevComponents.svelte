<script lang="ts">
  import PageHead from "$lib/components/PageHead.svelte";
  import ProfileAvatar from "$lib/components/ProfileAvatar.svelte";
  import ProfileLookPicker from "$lib/components/ProfileLookPicker.svelte";
  import Plus from "@lucide/svelte/icons/plus";
  import X from "@lucide/svelte/icons/x";
  import Search from "@lucide/svelte/icons/search";
  import Inbox from "@lucide/svelte/icons/inbox";
  import { LedgerService } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import ScheduleBadge from "$lib/components/ScheduleBadge.svelte";
  import Card from "$lib/components/Card.svelte";
  import CardGrid from "$lib/components/CardGrid.svelte";
  import CardHeader from "$lib/components/CardHeader.svelte";
  import Section from "$lib/components/Section.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import ListRow from "$lib/components/ListRow.svelte";
  import Metric from "$lib/components/Metric.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import SpendRow from "$lib/components/SpendRow.svelte";
  import ReviewGroups from "$lib/components/ReviewGroups.svelte";
  import ReviewChoices from "$lib/components/ReviewChoices.svelte";
  import BackLink from "$lib/components/BackLink.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import TitleBar from "$lib/components/TitleBar.svelte";
  import HelpTip from "$lib/components/HelpTip.svelte";
  import Popover from "$lib/components/Popover.svelte";
  import DateInput from "$lib/components/DateInput.svelte";
  import Field from "$lib/components/Field.svelte";
  import FilterBar from "$lib/components/FilterBar.svelte";
  import OptionGrid from "$lib/components/OptionGrid.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import CommandPalette, { type PaletteSection } from "$lib/components/CommandPalette.svelte";
  import ShortcutEditor from "$lib/components/ShortcutEditor.svelte";
  import DevCharts from "./DevCharts.svelte";

  let name = $state("Lucas");
  let dialogOpen = $state(false);
  let devKeys = $state([
    { id: "a", label: m.shortcut_new_entry(), group: "g", keys: "n", defaultKeys: "n" },
    { id: "b", label: m.shortcut_import(), group: "g", keys: "ctrl+i", defaultKeys: "i" },
    { id: "c", label: m.shortcut_help(), group: "g", keys: "?", defaultKeys: "?", fixed: true },
  ]);
  let paletteOpen = $state(false);
  let paletteText = $state("");
  const paletteSections = $derived<PaletteSection[]>([
    {
      id: "actions",
      title: m.cmdbar_group_actions(),
      items: [
        { id: "a", label: m.shortcut_new_expense(), shortcut: "g" },
        { id: "b", label: m.shortcut_import(), shortcut: "i" },
      ],
    },
    {
      id: "settings",
      title: m.cmdbar_group_settings(),
      items: [{ id: "c", label: m.shortcut_toggle_width(), end: m.cmdbar_on() }],
    },
  ]);
  let ledgerPath = $state("");

  // One real error end to end: a service call fails with {code, params} and the message is
  // translated here.
  async function inspect() {
    try {
      const info = await LedgerService.InspectLedgerFile(ledgerPath);
      toasts.push({
        title: m.dev_inspect_result({ name: info.name, version: String(info.schemaVersion) }),
        tone: "success",
      });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  function showToasts() {
    toasts.push({
      title: m.dev_toast_title(),
      detail: m.dev_toast_detail(),
      tone: "success",
      action: { label: m.dev_toast_undo(), run: () => {} },
    });
    toasts.push({ title: m.dev_toast_title(), detail: m.dev_toast_detail() });
    toasts.push({ title: m.dev_field_error(), tone: "error" });
  }
  let devDate = $state("");
  let devOn = $state(false);
  let devPick = $state("a");
</script>

<section class="fp-screen">
  <PageHead title={m.dev_components_title()} />
  <p class="fp-muted">{m.dev_components_text()}</p>

  <div class="fp-card stack">
    <div class="fp-row">
      <Button variant="primary" icon={Plus} shortcut="N">{m.nav_home()}</Button>
      <Button variant="secondary">{m.nav_accounts()}</Button>
      <Button variant="soft">{m.nav_tags()}</Button>
      <Button variant="ghost">{m.nav_import()}</Button>
      <Button variant="quiet">{m.action_cancel()}</Button>
      <Button variant="danger">{m.dev_dialog_confirm()}</Button>
      <Button variant="primary" disabled>{m.nav_reports()}</Button>
    </div>
    <div class="fp-row">
      <IconButton icon={X} label={m.action_close()} shortcut="Esc" />
      <IconButton icon={Plus} label={m.nav_home()} variant="filled" />
      <IconButton icon={Plus} label={m.nav_home()} variant="soft" />
      <IconButton icon={Plus} label={m.nav_home()} variant="accent" />
      <IconButton icon={X} label={m.action_close()} size="sm" />
    </div>
    <ProfileAvatar color="green" icon="house" />
    <ProfileLookPicker />
    <div class="fp-row" data-testid="dev-atoms">
      <Amount value={123456} size="lg" />
      <Amount value={-4590} size="md" />
      <Amount value={-4590} />
      <Amount value={4590} muted />
      <Amount value={4590} account={{ type: "liability" }} />
      <Amount text="~ R$ 10,00" />
      <Amount value={4590} tone="income" />
      <Badge>{m.nav_accounts()}</Badge>
      <Badge tone="positive">{m.nav_home()}</Badge>
      <Badge tone="negative">{m.nav_tags()}</Badge>
      <Badge tone="warning" href="#/dev">{m.nav_import()}</Badge>
      <Badge tone="info">{m.nav_reports()}</Badge>
      <ScheduleBadge scheduleId={1} name={m.nav_plan()} />
      <ScheduleBadge compact scheduleId={1} name={m.nav_plan()} />
      <Badge tone="accent">{m.nav_home()}</Badge>
      <Badge tone="forecast">{m.nav_reports()}</Badge>
      <Badge tone="dashed">{m.nav_tags()}</Badge>
      <Badge tone="plain">{m.nav_tags()}</Badge>
    </div>
    <div class="fp-card" data-testid="dev-card-head">
      <CardHeader title={m.nav_reports()} subtitle={m.nav_home()}>
        {#snippet aside()}<Amount value={123456} size="md" /><IconButton
            icon={X}
            size="sm"
            label={m.action_close()}
          />{/snippet}
      </CardHeader>
    </div>
    <ReviewGroups
      onaccept={() => {}}
      groups={[
        {
          key: "loose",
          title: m.imp_groups_loose(),
          single: true,
          rows: [{ id: 1, date: "02/03/2026", description: "Compra avulsa", tags: [], amount: "−12,00", done: false }],
        },
      ]}
    >
      {#snippet solo()}<p>Compra avulsa</p>{/snippet}
    </ReviewGroups>
    <ReviewChoices likely={[]} accounts={[]} />
    <div data-testid="dev-card-grid">
      <CardGrid>
        {#each [m.nav_home(), m.nav_accounts(), m.nav_plan()] as title (title)}
          <section class="fp-card">
            <ReviewGroups
              onaccept={() => {}}
              groups={[
                {
                  key: "a",
                  title: m.nav_import(),
                  rows: [
                    { id: 1, date: "02/12/2026", description: m.nav_home(), tags: [], amount: "−21,20", done: false },
                    {
                      id: 2,
                      date: "03/12/2026",
                      description: m.nav_reports(),
                      tags: [],
                      flag: m.imp_groups_different(),
                      amount: "−15,00",
                      done: false,
                    },
                  ],
                },
              ]}
            />
          </section>

          <section class="fp-card">
            <CardHeader {title} />
            <div class="fp-card-body"><p class="fp-muted">{m.placeholder_text()}</p></div>
            <div class="fp-card-foot">
              <a class="fp-btn fp-btn--soft" href="#/dev/componentes">{m.nav_reports()}</a>
            </div>
          </section>
        {/each}
      </CardGrid>
    </div>
    <div class="fp-row" data-testid="dev-metrics">
      <Metric label={m.nav_home()} value={1234567} size="display" />
      <Metric label={m.nav_reports()} value={-4590} size="lg" tone="negative" />
      <Metric label={m.nav_accounts()} value={4590} tone="positive">
        {#snippet caption()}<span class="fp-metric-sub">{m.nav_tags()}</span>{/snippet}
      </Metric>
    </div>
    <ul class="rows" data-testid="dev-list-row">
      <ListRow>
        {#snippet start()}<span class="fp-tile"><Plus class="fp-ico fp-ico--sm" aria-hidden="true" /></span><span
            class="fp-acc-name">{m.nav_accounts()}</span
          >{/snippet}
        {#snippet middle()}<Badge tone="warning">{m.nav_import()}</Badge>{/snippet}
        {#snippet end()}
          <Amount value={-4590} />
          <RowActions label={m.nav_accounts()} items={[{ label: m.nav_tags(), onselect: () => {} }]}>
            {#snippet primary()}<IconButton icon={X} size="sm" label={m.action_close()} />{/snippet}
          </RowActions>
        {/snippet}
      </ListRow>
    </ul>
    <div class="spends" data-testid="dev-spend-row">
      <SpendRow label={m.nav_home()} value={268000} limit={270000} largest={268000} testid="dev-spend-near" />
      <SpendRow label={m.nav_reports()} value={194000} limit={180000} largest={268000} testid="dev-spend-over">
        <SpendRow sub label={m.nav_tags()} value={46500} limit={30000} largest={268000} />
      </SpendRow>
      <SpendRow label={m.nav_accounts()} value={41000} limit={60000} largest={268000} testid="dev-spend-within" />
      <SpendRow label={m.nav_import()} value={32000} largest={268000} testid="dev-spend-plain" onselect={() => {}}>
        {#snippet action()}<Button variant="ghost" size="sm">+</Button>{/snippet}
      </SpendRow>
      <SpendRow label={m.nav_tags()} value={140000} largest={268000} shared={60000} />
    </div>
    <p class="fp-row" data-testid="dev-links">
      <TextLink href="#/dev/componentes">{m.nav_reports()}</TextLink>
      <TextLink tone="name" onclick={() => {}}>{m.nav_accounts()}</TextLink>
      <BackLink to={m.nav_home()} label={m.action_close()} onclick={() => {}} />
    </p>
    <div data-testid="dev-page-head">
      <PageHead
        title={m.nav_accounts()}
        help={m.dev_field_hint()}
        back={{ to: m.nav_home(), label: m.action_close(), onclick: () => {} }}
      >
        {#snippet secondary()}
          <Popover label={m.view_menu_panel()} triggerClass="fp-btn fp-btn--secondary">
            {#snippet trigger()}{m.view_menu()}{/snippet}
            <Switch label={m.nav_tags()} bind:checked={devOn} />
          </Popover>
        {/snippet}
        {#snippet primary()}<Button variant="primary" icon={Plus}>{m.nav_accounts()}</Button>{/snippet}
      </PageHead>
      <HelpTip title={m.nav_reports()} text={m.dev_field_hint()} />
    </div>
    <div class="stack" data-testid="dev-titlebar">
      <TitleBar commandShortcut="Ctrl K" oncommand={() => {}} resizeEdge={false} />
      <TitleBar maximized />
    </div>
    <div class="fields" data-testid="dev-form-atoms">
      <DateInput label={m.dev_field_label()} bind:value={devDate} hint={m.date_input_keys()} />
      <Field label={m.nav_reports()} hint={m.dev_field_hint()}>
        {#snippet children(c)}<div class="fp-control">
            <input id={c.id} class="fp-input" aria-describedby={c.describedBy} />
          </div>{/snippet}
      </Field>
      <Switch label={m.nav_tags()} description={m.dev_field_hint()} bind:checked={devOn} />
    </div>
    <Segment
      label={m.nav_reports()}
      bind:value={devPick}
      options={[
        { value: "a", label: m.nav_home() },
        { value: "b", label: m.nav_accounts() },
      ]}
    />
    <Segment
      size="sm"
      label={m.nav_reports()}
      bind:value={devPick}
      options={[
        { value: "a", label: m.nav_home() },
        { value: "b", label: m.nav_accounts() },
      ]}
    />
    <OptionGrid
      label={m.nav_accounts()}
      bind:value={devPick}
      options={[
        { value: "a", label: m.nav_home() },
        { value: "b", label: m.nav_accounts() },
        { value: "c", label: m.nav_tags() },
      ]}
      columns={3}
    />
    <FilterBar
      label={m.nav_reports()}
      filtered={devOn}
      pills={devOn ? [{ key: "t", label: m.nav_tags(), onremove: () => (devOn = false) }] : []}
      onclear={() => (devOn = false)}
    >
      {#snippet main()}<TextField label={m.nav_reports()} icon={Search} />{/snippet}
      {#snippet more()}<Switch label={m.nav_tags()} bind:checked={devOn} />{/snippet}
    </FilterBar>
    <div class="fields">
      <TextField label={m.dev_field_label()} bind:value={name} hint={m.dev_field_hint()} />
      <TextField label={m.dev_field_label()} value={name} error={m.dev_field_error()} />
      <TextField label={m.nav_reports()} icon={Search} shortcut="/" type="search" />
    </div>
    <div class="fields">
      <TextField label={m.dev_inspect_label()} hint={m.dev_inspect_hint()} bind:value={ledgerPath} />
      <div class="fp-row"><Button onclick={inspect}>{m.dev_inspect_action()}</Button></div>
    </div>
    <div class="fp-row">
      <Button onclick={() => (dialogOpen = true)}>{m.dev_open_dialog()}</Button>
      <Button onclick={showToasts}>{m.dev_show_toast()}</Button>
      <Button onclick={() => (paletteOpen = true)}>{m.shortcut_command_bar()}</Button>
    </div>
  </div>

  <Card pad="work">
    <ShortcutEditor
      items={devKeys}
      groupTitle={() => m.shortcuts_group_general()}
      onchange={(id, spec, takeFrom) =>
        (devKeys = devKeys.map((k) =>
          k.id === id ? { ...k, keys: spec } : k.id === takeFrom ? { ...k, keys: "" } : k,
        ))}
      onreset={(id) => (devKeys = devKeys.map((k) => (k.id === id ? { ...k, keys: k.defaultKeys } : k)))}
      onresetall={() => (devKeys = devKeys.map((k) => ({ ...k, keys: k.defaultKeys })))}
      onrecording={() => {}}
    />
  </Card>
  <Card center
    ><EmptyState
      icon={Inbox}
      title={m.placeholder_title()}
      text={m.placeholder_text()}
      actions={[{ label: m.nav_home(), variant: "primary", onclick: () => {} }]}
    /></Card
  >
  <Section title={m.nav_reports()} data-testid="dev-section">
    <Card pad="work"
      ><EmptyState
        compact
        tone="neutral"
        icon={Inbox}
        title={m.placeholder_title()}
        text={m.placeholder_text()}
      /></Card
    >
  </Section>

  <h2 class="text-title-3">{m.dev_charts_title()}</h2>
  <p class="fp-muted">{m.dev_charts_text()}</p>
  <h3 class="text-title-3">{m.dev_theme_current()}</h3>
  <div data-testid="charts-current"><DevCharts /></div>
  <h3 class="text-title-3">{m.dev_theme_dark()}</h3>
  <div class="dark-panel" data-theme="dark" data-testid="charts-dark"><DevCharts /></div>
</section>

<CommandPalette
  bind:open={paletteOpen}
  bind:value={paletteText}
  sections={paletteSections}
  placeholder={m.cmdbar_placeholder_command()}
  empty={m.cmdbar_empty({ term: "" })}
  onpick={() => {}}
/>

<Dialog
  bind:open={dialogOpen}
  title={m.dev_dialog_title()}
  description={m.dev_dialog_text()}
  tone="danger"
  confirmLabel={m.dev_dialog_confirm()}
/>

<style>
  .spends {
    max-width: 460px;
  }
  p {
    margin: 0;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: var(--space-4);
  }
  .dark-panel {
    background: var(--bg);
    color: var(--ink);
    padding: var(--space-4);
    border-radius: var(--radius-xl);
  }
</style>
