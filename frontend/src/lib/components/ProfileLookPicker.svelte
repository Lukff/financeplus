<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { PROFILE_COLORS, PROFILE_ICONS, profileColor, profileIcon } from "$lib/profileLook";
  import ProfileAvatar from "./ProfileAvatar.svelte";

  interface Props {
    color?: string;
    icon?: string;
    /** With it the caller owns the choice: a save that fails leaves the old one pressed. */
    onchange?: (look: { color: string; icon: string }) => void;
  }

  let { color = $bindable(""), icon = $bindable(""), onchange }: Props = $props();
  const uid = $props.id();

  function pick(next: { color?: string; icon?: string }) {
    const look = { color: next.color ?? color, icon: next.icon ?? icon };
    if (onchange) return onchange(look);
    ({ color, icon } = look);
  }
</script>

<div class="fp-field">
  <span class="fp-label" id="color-{uid}">{m.look_color_label()}</span>
  <div class="fp-swatches" role="group" aria-labelledby="color-{uid}">
    {#each PROFILE_COLORS as c (c.id)}
      <button
        type="button"
        class="fp-swatch"
        aria-pressed={c.id === profileColor(color)}
        aria-label={c.label()}
        title={c.label()}
        onclick={() => pick({ color: c.id })}
      >
        <ProfileAvatar color={c.id} {icon} />
      </button>
    {/each}
  </div>
</div>
<div class="fp-field">
  <span class="fp-label" id="icon-{uid}">{m.look_icon_label()}</span>
  <div class="fp-swatches" role="group" aria-labelledby="icon-{uid}">
    {#each PROFILE_ICONS as i (i.id)}
      <button
        type="button"
        class="fp-swatch"
        aria-pressed={i.id === profileIcon(icon).id}
        aria-label={i.label()}
        title={i.label()}
        onclick={() => pick({ icon: i.id })}
      >
        <ProfileAvatar {color} icon={i.id} />
      </button>
    {/each}
  </div>
</div>
