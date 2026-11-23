<script lang="ts">
  import CircleHelp from "@lucide/svelte/icons/circle-help";
  import { m } from "$lib/paraglide/messages";
  import Popover from "./Popover.svelte";

  interface Props {
    /** What the explanation is about (the page or tab title). */
    title: string;
    text: string;
  }

  let { title, text }: Props = $props();
</script>

<Popover
  label={m.help_tip_label({ title })}
  triggerLabel={m.help_tip_label({ title })}
  triggerClass="fp-iconbtn fp-iconbtn--sm"
  role="note"
  width="320px"
  testid="help-tip"
>
  {#snippet trigger()}<CircleHelp class="fp-ico" aria-hidden="true" />{/snippet}
  <p class="text">{text}</p>
</Popover>

<style>
  .text {
    margin: 0;
    color: var(--ink);
  }
</style>
