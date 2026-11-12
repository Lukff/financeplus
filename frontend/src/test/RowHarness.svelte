<script lang="ts">
  // Test harness: Svelte snippets that hold components cannot be written in a .ts test, so the
  // composition under test (ListRow + RowActions + Menu) lives here.
  import ListRow from "$lib/components/ListRow.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import Amount from "$lib/components/Amount.svelte";
</script>

<ul>
  <ListRow data-testid="row">
    {#snippet start()}Café{/snippet}
    {#snippet end()}
      <Amount value={-500} />
      <RowActions label="Mais ações: Café" items={[{ label: "Excluir", tone: "negative", onselect: () => {} }]} />
    {/snippet}
  </ListRow>
</ul>
