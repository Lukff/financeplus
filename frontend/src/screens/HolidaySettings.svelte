<script lang="ts">
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { HolidayService } from "$bindings";
  import type { HolidayYearView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatDate } from "$lib/format";
  import { holidayName } from "$lib/holidays";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import TextField from "$lib/components/TextField.svelte";

  let year = $state(new Date().getFullYear());
  let view = $state.raw<HolidayYearView | null>(null);
  let error = $state("");
  let date = $state("");
  let name = $state("");
  let yearly = $state(true);
  let formError = $state("");

  async function load() {
    error = "";
    try {
      view = await HolidayService.Year(year);
    } catch (e) {
      error = errorMessage(e);
    }
  }

  $effect(() => {
    void year;
    load();
  });

  async function add() {
    formError = "";
    try {
      await HolidayService.Create({ date, name, yearly });
      toasts.push({ title: m.holidays_toast_added(), tone: "success" });
      date = "";
      name = "";
      await load();
    } catch (e) {
      formError = errorMessage(e);
    }
  }

  async function remove(id: number) {
    try {
      await HolidayService.Delete(id);
      toasts.push({ title: m.holidays_toast_removed(), tone: "success" });
      await load();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function setCarnival(on: boolean) {
    try {
      await HolidayService.SetCarnival(on);
      await load();
    } catch (e) {
      error = errorMessage(e);
    }
  }
</script>

<div class="fp-card block" data-testid="holidays">
  <div class="head">
    <h2 class="text-title-3">{m.holidays_title()}</h2>
    <p class="hint">{m.holidays_hint()}</p>
  </div>

  <label class="fp-check">
    <input type="checkbox" checked={view?.carnival ?? false} onchange={(e) => setCarnival(e.currentTarget.checked)} />
    {m.holidays_carnival()}
  </label>

  <div class="years">
    <IconButton icon={ChevronLeft} label={m.holidays_prev_year()} onclick={() => (year -= 1)} />
    <strong data-testid="holidays-year">{year}</strong>
    <IconButton icon={ChevronRight} label={m.holidays_next_year()} onclick={() => (year += 1)} />
  </div>

  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if view}
    <ul class="list">
      {#each view.items ?? [] as h (`${h.date}-${h.key}-${h.id}`)}
        <li class={[h.optional && !view.carnival && "off"]} data-testid="holiday-row">
          <span class="fp-tnum">{formatDate(h.date)}</span>
          <span>
            {h.national ? holidayName(h.key) : h.name}
            {#if h.national}<span class="fp-badge">{m.holidays_national()}</span>{/if}
            {#if h.optional}<span class="fp-badge fp-badge--dashed">{view.carnival ? m.holidays_optional_on() : m.holidays_optional_off()}</span>{/if}
            {#if h.yearly}<span class="fp-badge fp-badge--accent">{m.holidays_yearly_badge()}</span>{/if}
          </span>
          {#if !h.national}
            <IconButton icon={Trash2} size="sm" label={m.holidays_remove_aria({ name: h.name })} onclick={() => remove(h.id)} />
          {:else}<span></span>{/if}
        </li>
      {/each}
    </ul>
  {/if}

  <form
    class="add"
    onsubmit={(event) => {
      event.preventDefault();
      add();
    }}
  >
    <h3 class="text-title-3">{m.holidays_add_title()}</h3>
    <div class="row">
      <div class="fp-field">
        <label class="fp-label" for="holiday-date">{m.holidays_add_date()}</label>
        <div class="fp-control"><input id="holiday-date" class="fp-input" type="date" bind:value={date} /></div>
      </div>
      <TextField label={m.holidays_add_name()} bind:value={name} autocomplete="off" />
    </div>
    <label class="fp-check"><input type="checkbox" bind:checked={yearly} />{m.holidays_add_yearly()}</label>
    {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
    <div><Button type="submit" variant="secondary" disabled={!date || !name.trim()}>{m.holidays_add_confirm()}</Button></div>
  </form>
</div>

<style>
  .block {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    max-width: 560px;
  }
  .head h2,
  .hint {
    margin: 0;
  }
  .hint {
    color: var(--ink-muted);
  }
  .years {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .list li {
    display: grid;
    grid-template-columns: 90px 1fr auto;
    gap: var(--space-3);
    align-items: center;
    padding: 5px 0;
    border-top: 1px solid var(--line);
  }
  .list li.off {
    color: var(--ink-muted);
  }
  .add {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .add h3 {
    margin: 0;
  }
  .row {
    display: grid;
    grid-template-columns: 170px 1fr;
    gap: var(--space-4);
    align-items: start;
  }
</style>
