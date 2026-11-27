<script lang="ts">
  // Test harness: a dialog opened from inside a forecast table row, the way row actions open theirs.
  import Dialog from "$lib/components/Dialog.svelte";

  let { title }: { title: string } = $props();
  let open = $state(true);
</script>

<div class="fp">
  <div class="fp-table" style="--cols: 120px 40px">
    <div class="fp-tr fp-tr--body fp-tr--forecast fp-tr--void" role="row">
      <span role="cell">Linha</span>
      <span role="cell">
        <Dialog bind:open {title} description="O previsto sai das projeções e do Início." confirmLabel="Descartar" />
      </span>
    </div>
  </div>
</div>
