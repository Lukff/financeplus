<script lang="ts">
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { ImportService } from "$bindings";
  import type { ImportCSVPreview, ImportCSVSettings, ImportFile, ImportProfileInfo } from "$bindings";
  import Amount from "$lib/components/Amount.svelte";
  import Button from "$lib/components/Button.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import Select from "$lib/components/Select.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import { errorMessage } from "$lib/errors";
  import { logFailure } from "$lib/logFailure";
  import { formatDate } from "$lib/format";
  import {
    columnOptions,
    DATE_FORMATS,
    DELIMITERS,
    mappingProblemText,
    previewHead,
    withDescriptions,
  } from "$lib/importMapping";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import { untrack } from "svelte";

  interface Props {
    fileName: string;
    /** The file as base64, sent with every call. */
    data: string;
    mapping: NonNullable<ImportFile["mapping"]>;
    oncancel: () => void;
    /** Called with the file read with the confirmed mapping, the mapping and its saved profile (0 when none). */
    oncontinue: (info: ImportFile, settings: ImportCSVSettings, profileId: number) => void;
  }

  let { fileName, data, mapping, oncancel, oncontinue }: Props = $props();
  let busy = $state(false);

  /** Saves the mapping when it is named, reads the file with it and hands the result on. */
  async function proceed() {
    busy = true;
    try {
      const settings = $state.snapshot(withDescriptions(s, Number(desc1), Number(desc2))) as ImportCSVSettings;
      let id = Number(profileId);
      if (name.trim()) id = (await ImportService.SaveProfile({ id, name: name.trim(), settings, data })).id;
      const info = await ImportService.ReadMapped({ data, fileName, settings, profileId: id });
      oncontinue(info, settings, id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    } finally {
      busy = false;
    }
  }

  let profiles = $state.raw<ImportProfileInfo[]>(untrack(() => mapping.profiles ?? []));
  let profileId = $state<number | string>(untrack(() => mapping.profileId));
  let s = $state<ImportCSVSettings>(untrack(() => structuredClone(mapping.settings)));
  let desc1 = $state<number | string>(untrack(() => mapping.settings.descriptionColumns?.[0] ?? -1));
  let desc2 = $state<number | string>(untrack(() => mapping.settings.descriptionColumns?.[1] ?? -1));
  let name = $state(untrack(() => profiles.find((p) => p.id === mapping.profileId)?.name ?? ""));
  let confirmDelete = $state(false);
  let preview = $state.raw<ImportCSVPreview | null>(null);

  const settings = $derived(withDescriptions(s, Number(desc1), Number(desc2)));
  const chosen = $derived(profiles.find((p) => p.id === Number(profileId)));
  const columns = $derived(columnOptions(preview, s.hasHeader));
  const optional = $derived([{ value: -1, label: m.impmap_none() }, ...columns]);
  const required = $derived([{ value: -1, label: m.impmap_choose() }, ...columns]);
  const head = $derived(previewHead(preview, s.hasHeader));
  const problem = $derived(preview?.problem ? mappingProblemText(preview.problem) : "");

  let seq = 0;
  $effect(() => {
    const body = { data, settings: $state.snapshot(settings) as ImportCSVSettings };
    const mine = ++seq;
    const timer = setTimeout(() => {
      ImportService.CSVPreview(body)
        .then((p) => {
          if (mine === seq) preview = p;
        })
        .catch(logFailure);
    }, 120);
    return () => clearTimeout(timer);
  });

  let lastProfile = untrack(() => Number(profileId));
  $effect(() => {
    const id = Number(profileId);
    if (id === lastProfile) return;
    lastProfile = id;
    untrack(() => pickProfile(id));
  });

  function pickProfile(id: number) {
    confirmDelete = false;
    const p = profiles.find((x) => x.id === id);
    if (!p) {
      name = "";
      return;
    }
    s = structuredClone(p.settings);
    desc1 = p.settings.descriptionColumns?.[0] ?? -1;
    desc2 = p.settings.descriptionColumns?.[1] ?? -1;
    name = p.name;
  }

  async function renameChosen() {
    if (!chosen) return;
    try {
      await ImportService.RenameProfile(chosen.id, name);
      profiles = profiles.map((p) => (p.id === chosen.id ? { ...p, name: name.trim() } : p));
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  async function deleteChosen() {
    if (!chosen) return;
    if (!confirmDelete) {
      confirmDelete = true;
      return;
    }
    try {
      await ImportService.DeleteProfile(chosen.id);
      profiles = profiles.filter((p) => p.id !== chosen.id);
      profileId = 0;
      name = "";
      confirmDelete = false;
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  const ready = $derived(!!preview && !preview.problem && !busy);
  const kinds = $derived([
    { value: "bank", label: m.impmap_kind_bank() },
    { value: "credit_card", label: m.impmap_kind_card() },
  ]);
  const modes = $derived([
    { value: "signed", label: m.impmap_mode_signed() },
    { value: "split", label: m.impmap_mode_split() },
  ]);
  const delimiters = $derived(DELIMITERS.map((d) => ({ value: d.value, label: d.label() })));
  const thousands = $derived([
    { value: "", label: m.impmap_thousands_none() },
    { value: ".", label: m.impmap_sep_dot() },
    { value: ",", label: m.impmap_sep_comma() },
    { value: " ", label: m.impmap_sep_space() },
  ]);
  const decimals = $derived([
    { value: ",", label: m.impmap_sep_comma() },
    { value: ".", label: m.impmap_sep_dot() },
  ]);
  const encodings = [
    { value: "utf-8", label: "UTF-8" },
    { value: "windows-1252", label: "Windows-1252" },
  ];
  const dateFormats = DATE_FORMATS.map((f) => ({ value: f, label: f.replace("YYYY", "AAAA").replace("YY", "AA") }));
  const profileOptions = $derived([
    { value: 0, label: m.impmap_profile_new() },
    ...profiles.map((p) => ({ value: p.id, label: p.name })),
  ]);

  function skip(value: string): number {
    const n = Number.parseInt(value, 10);
    return Number.isFinite(n) && n > 0 ? Math.min(n, 1000) : 0;
  }
</script>

<div class="fp-card map-card" data-testid="import-map">
  <h2 class="fp-card-title">{m.impmap_title()}</h2>
  <p class="fp-muted">{m.impmap_intro({ file: fileName })}</p>

  <div class="grid">
    <Select
      label={m.impmap_profile()}
      options={profileOptions}
      bind:value={profileId}
      hint={m.impmap_profile_hint()}
      id="map-profile"
    />
    <TextField
      label={m.impmap_name()}
      bind:value={name}
      hint={chosen ? m.impmap_name_update() : m.impmap_name_hint()}
      data-testid="map-name"
    />
  </div>
  {#if chosen}
    <div class="fp-actions">
      <Button variant="ghost" onclick={renameChosen} disabled={!name.trim() || name.trim() === chosen.name}>
        {m.impmap_rename()}
      </Button>
      <Button variant="ghost" onclick={deleteChosen} data-testid="map-delete">
        {confirmDelete ? m.impmap_delete_confirm() : m.impmap_delete()}
      </Button>
    </div>
  {/if}
</div>

<div class="fp-card map-card">
  <h2 class="fp-card-title">{m.impmap_file_title()}</h2>
  <div class="grid">
    <Select label={m.impmap_delimiter()} options={delimiters} bind:value={s.delimiter} id="map-delimiter" />
    <Select label={m.impmap_encoding()} options={encodings} bind:value={s.encoding} id="map-encoding" />
    <TextField
      label={m.impmap_skip_start()}
      type="number"
      min="0"
      value={String(s.skipStart)}
      oninput={(e) => (s.skipStart = skip(e.currentTarget.value))}
    />
    <TextField
      label={m.impmap_skip_end()}
      type="number"
      min="0"
      value={String(s.skipEnd)}
      oninput={(e) => (s.skipEnd = skip(e.currentTarget.value))}
    />
  </div>
  <Switch bind:checked={s.hasHeader} label={m.impmap_has_header()} testid="map-has-header" />
  <div class="fp-field">
    <span class="fp-label" id="map-kind-label">{m.impmap_kind()}</span>
    <Segment options={kinds} bind:value={s.kind} labelledby="map-kind-label" />
  </div>
</div>

<div class="fp-card map-card">
  <h2 class="fp-card-title">{m.impmap_columns_title()}</h2>
  <div class="grid">
    <Select label={m.impmap_date()} options={required} bind:value={s.dateColumn} id="map-date" />
    <Select label={m.impmap_date_format()} options={dateFormats} bind:value={s.dateFormat} id="map-date-format" />
    <Select label={m.impmap_description()} options={required} bind:value={desc1} id="map-desc1" />
    <Select
      label={m.impmap_description2()}
      options={optional}
      bind:value={desc2}
      hint={m.impmap_description2_hint()}
      id="map-desc2"
    />
  </div>
  <div class="fp-field">
    <span class="fp-label" id="map-mode-label">{m.impmap_amount()}</span>
    <Segment options={modes} bind:value={s.amountMode} labelledby="map-mode-label" />
  </div>
  <div class="grid">
    {#if s.amountMode === "split"}
      <Select label={m.impmap_in()} options={required} bind:value={s.inColumn} id="map-in" />
      <Select label={m.impmap_out()} options={required} bind:value={s.outColumn} id="map-out" />
    {:else}
      <Select label={m.impmap_amount_column()} options={required} bind:value={s.amountColumn} id="map-amount" />
    {/if}
    <Select label={m.impmap_decimal()} options={decimals} bind:value={s.decimal} id="map-decimal" />
    <Select label={m.impmap_thousands()} options={thousands} bind:value={s.thousands} id="map-thousands" />
  </div>
  <Switch bind:checked={s.invert} label={m.impmap_invert()} description={m.impmap_invert_hint()} testid="map-invert" />
  <div class="grid">
    <Select label={m.impmap_time()} options={optional} bind:value={s.timeColumn} id="map-time" />
    <Select label={m.impmap_id()} options={optional} bind:value={s.idColumn} id="map-id" />
    <Select label={m.impmap_balance()} options={optional} bind:value={s.balanceColumn} id="map-balance" />
  </div>
</div>

<div class="fp-card map-card" data-testid="map-preview">
  <h2 class="fp-card-title">{m.impmap_preview_title()}</h2>
  {#if preview && (preview.rows ?? []).length > 0}
    <p class="fp-card-label">{m.impmap_preview_raw({ count: String(preview.total) })}</p>
    <div class="fp-table-scroll">
      <table class="fp-htable" data-testid="map-raw">
        <thead>
          <tr>
            {#each head as h, i (i)}<th>{h}</th>{/each}
          </tr>
        </thead>
        <tbody>
          {#each (preview.rows ?? []).slice(0, 6) as row, r (r)}
            <tr>
              {#each head as _, i (i)}<td>{row?.[i] ?? ""}</td>{/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#if problem}
    <div class="fp-hint fp-hint--error" role="alert" data-testid="map-problem">
      <TriangleAlert class="fp-ico" aria-hidden="true" />
      <div>{problem}</div>
    </div>
  {:else if preview && (preview.lines ?? []).length > 0}
    <p class="fp-card-label">{m.impmap_preview_read()}</p>
    <div class="fp-table-scroll">
      <table class="fp-htable" data-testid="map-read">
        <thead>
          <tr>
            <th>{m.impmap_col_date()}</th>
            <th>{m.impmap_col_description()}</th>
            <th class="fp-num">{m.impmap_col_amount()}</th>
          </tr>
        </thead>
        <tbody>
          {#each (preview.lines ?? []).slice(0, 6) as line (line.line)}
            <tr>
              <td>{formatDate(line.date)}{line.time ? ` ${line.time}` : ""}</td>
              <td>{line.description}</td>
              <td class="fp-num"><Amount value={line.amount} /></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="fp-muted">{s.kind === "credit_card" ? m.impmap_preview_sign_card() : m.impmap_preview_sign_bank()}</p>
  {/if}
</div>

<div class="fp-actions">
  <Button variant="ghost" onclick={oncancel}>{m.imp_cancel()}</Button>
  <Button variant="primary" disabled={!ready} onclick={proceed} data-testid="map-continue">
    {busy ? m.imp_checking() : m.impmap_continue()}
  </Button>
</div>

<style>
  .map-card {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: var(--space-4);
  }
</style>
