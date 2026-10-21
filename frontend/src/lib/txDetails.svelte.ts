export interface TxDetailsRequest {
  transactionId: number;
  /** Opens straight in the advanced editor instead of the read-only view. */
  edit?: boolean;
  /** Opens the editor prefilled to divide a simple expense into several parts. */
  divide?: boolean;
}

/** Opens the transaction details panel from anywhere (the register rows, for now). */
class TxDetailsState {
  open = $state(false);
  request = $state.raw<TxDetailsRequest>({ transactionId: 0 });

  show(request: TxDetailsRequest) {
    this.request = request;
    this.open = true;
  }
}

export const txDetails = new TxDetailsState();
