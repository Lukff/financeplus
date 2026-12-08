<script lang="ts">
  import { profileColor, profileIcon } from "$lib/profileLook";

  interface Props {
    color?: string;
    icon?: string;
  }

  let { color, icon }: Props = $props();
  const Icon = $derived(profileIcon(icon).icon);
</script>

<span class={["fp-avatar", `fp-avatar--${profileColor(color)}`]} aria-hidden="true">
  <Icon class="fp-ico" />
</span>
