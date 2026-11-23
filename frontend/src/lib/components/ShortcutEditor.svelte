<script lang="ts" module>
  export interface EditableShortcut {
    id: string;
    label: string;
    group: string;
    /** Key spec in force; "" when it has none. */
    keys: string;
    defaultKeys: string;
    /** Cannot change (the shortcuts list). */
    fixed?: boolean;
  }
</script>

<script lang="ts">
  import { tick } from "svelte";
  import { keyLabel, specFromEvent } from "$lib/keys";
  import { m } from "$lib/paraglide/messages";
  import Button from "./Button.svelte";

  interface Props {
    /** In display order; consecutive items with the same `group` share a heading. */
    items: EditableShortcut[];
    groupTitle: (group: string) => string;
    /** Gives `spec` to `id`; `takeFrom` is the shortcut that loses it (left without a key). */
    onchange: (id: string, spec: string, takeFrom: string | null) => void;
    onreset: (id: string) => void;
    onresetall: () => void;
    /** True while a key is being recorded: the caller pauses the global shortcuts. */
    onrecording: (recording: boolean) => void;
  }

  let { items, groupTitle, onchange, onreset, onresetall, onrecording }: Props = $props();

  let recording = $state<string | null>(null);
  /** A recorded key that another shortcut already has, waiting for "Trocar" or "Cancelar". */
  let pending = $state<{ id: string; spec: string; owner: EditableShortcut } | null>(null);
  let root = $state<HTMLElement>();

  const changed = $derived(items.some((i) => !i.fixed && i.keys !== i.defaultKeys));
  const groups = $derived(
    items.reduce<{ group: string; items: EditableShortcut[] }[]>((out, item) => {
      const last = out.at(-1);
      if (last?.group === item.group) last.items.push(item);
      else out.push({ group: item.group, items: [item] });
      return out;
    }, []),
  );

  async function start(id: string) {
    pending = null;
    recording = id;
    onrecording(true);
    await tick();
    root?.querySelector<HTMLElement>(`[data-recorder="${CSS.escape(id)}"]`)?.focus();
  }

  function stop() {
    recording = null;
    onrecording(false);
  }

  function focusChange(id: string) {
    void tick().then(() => root?.querySelector<HTMLElement>(`[data-change="${CSS.escape(id)}"]`)?.focus());
  }

  // While recording, the next key (or combination) is the new key; Esc gives up.
  $effect(() => {
    const id = recording;
    if (!id) return;
    const onKeydown = (event: KeyboardEvent) => {
      event.preventDefault();
      event.stopPropagation();
      if (event.key === "Escape") {
        stop();
        focusChange(id);
        return;
      }
      const spec = specFromEvent(event);
      if (!spec) return;
      stop();
      const owner = items.find((i) => i.id !== id && i.keys === spec);
      if (owner) {
        pending = { id, spec, owner };
        return;
      }
      onchange(id, spec, null);
      focusChange(id);
    };
    window.addEventListener("keydown", onKeydown, true);
    return () => window.removeEventListener("keydown", onKeydown, true);
  });

  // Leaving the screen mid-recording must not leave the shortcuts paused.
  $effect(() => () => {
    if (recording) onrecording(false);
  });

  function swap() {
    if (!pending) return;
    const { id, spec, owner } = pending;
    pending = null;
    onchange(id, spec, owner.id);
    focusChange(id);
  }
</script>

<div class="editor" bind:this={root} data-testid="shortcut-editor">
  {#each groups as g (g.group)}
    <section>
      <h3 class="text-label fp-muted">{groupTitle(g.group)}</h3>
      <ul>
        {#each g.items as item (item.id)}
          <li data-shortcut={item.id}>
            <span class="label">{item.label}</span>
            {#if recording === item.id}
              <span class="fp-kbd recorder" tabindex="-1" data-recorder={item.id} role="status"
                >{m.shortcuts_recording()}</span
              >
            {:else if item.keys}
              <kbd class="fp-kbd">{keyLabel(item.keys)}</kbd>
            {:else}
              <span class="fp-muted text-caption">{m.shortcuts_none()}</span>
            {/if}
            <span class="fp-row-actions">
              {#if item.fixed}
                <span class="fp-muted text-caption">{m.shortcuts_fixed()}</span>
              {:else}
                {#if item.keys !== item.defaultKeys}
                  <Button
                    size="sm"
                    variant="quiet"
                    aria-label={m.shortcuts_default_aria({
                      name: item.label,
                      key: item.defaultKeys ? keyLabel(item.defaultKeys) : m.shortcuts_none(),
                    })}
                    onclick={() => onreset(item.id)}>{m.shortcuts_default()}</Button
                  >
                {/if}
                <Button
                  size="sm"
                  data-change={item.id}
                  aria-label={m.shortcuts_change_aria({ name: item.label })}
                  disabled={recording !== null}
                  onclick={() => start(item.id)}>{m.shortcuts_change()}</Button
                >
              {/if}
            </span>
          </li>
          {#if pending?.id === item.id}
            <li class="conflict" role="alert">
              {#if pending.owner.fixed}
                <span>{m.shortcuts_reserved({ key: keyLabel(pending.spec) })}</span>
                <Button
                  size="sm"
                  onclick={() => {
                    pending = null;
                    focusChange(item.id);
                  }}>{m.action_close()}</Button
                >
              {:else}
                <span>{m.shortcuts_conflict({ key: keyLabel(pending.spec), name: pending.owner.label })}</span>
                <span class="fp-row-actions">
                  <Button
                    size="sm"
                    variant="quiet"
                    onclick={() => {
                      pending = null;
                      focusChange(item.id);
                    }}>{m.action_cancel()}</Button
                  >
                  <Button size="sm" variant="primary" onclick={swap}>{m.shortcuts_swap()}</Button>
                </span>
              {/if}
            </li>
          {/if}
        {/each}
      </ul>
    </section>
  {/each}
  {#if changed}
    <div><Button onclick={onresetall}>{m.shortcuts_reset_all()}</Button></div>
  {/if}
</div>

<style>
  .editor {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  h3 {
    margin: 0 0 var(--space-1);
  }
  /* Rows apart enough that a focused button's ring (4px out) does not reach its neighbours. */
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-height: var(--size-row);
  }
  .label {
    flex: 1;
    min-width: 0;
  }
  .conflict {
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-md);
    background: var(--warning-soft);
    justify-content: space-between;
  }
</style>
