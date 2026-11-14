import { HomeService } from "$bindings";

/** The tree roots without a budget the Início spending card leaves out, shared by the card and "Personalizar". */
class HomeSpendingTrees {
  hidden = $state.raw<number[]>([]);

  async load(): Promise<void> {
    this.hidden = (await HomeService.HiddenTrees()) ?? [];
  }

  async save(ids: readonly number[]): Promise<void> {
    this.hidden = (await HomeService.SetHiddenTrees([...ids])) ?? [];
  }
}

export const homeSpendingTrees = new HomeSpendingTrees();
