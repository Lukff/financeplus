export interface StatementLine {
  date: string;
  amount: number;
  description: string;
  externalId: string;
}

export interface Statement<TCardInvoice = unknown> {
  source: string;
  sourceName: string;
  kind: "bank" | "credit_card";
  currency: string;
  periodStart: string;
  periodEnd: string;
  balance: number | null;
  balanceDate: string;
  externalAccountId: string;
  lines: StatementLine[];
  /** Set only by the card invoice importer (StatementInfo.CardInvoice). */
  cardInvoice?: TCardInvoice;
}
