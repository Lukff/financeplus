// The mock ledger's accounts, transactions and splits, shared by the mock services.

export type AccountType = "asset" | "liability" | "income" | "expense" | "equity";

export interface MockAccount {
  id: number;
  parentId: number;
  name: string;
  type: AccountType;
  subtype: string;
  currency?: string;
  placeholder: boolean;
  hidden: boolean;
  closed: boolean;
  /** A credit card's cycle days; 0 or absent when not set. */
  closingDay?: number;
  dueDay?: number;
  /** Closing and due dates an imported invoice stated, by closing month. */
  stated?: Record<string, { closing?: string; due?: string }>;
  /** Raw balance: debits positive, like the core's. */
  raw: number;
  entries: number;
}

export interface MockTx {
  id: number;
  date: string;
  time: string;
  description: string;
  notes: string;
  /** 0 for none. */
  payeeId: number;
  /** Raw amounts, debits positive; sum to zero. */
  splits: MockSplit[];
  importBatchId?: number;
  /** The batch that linked it as a transfer, which also shows it. */
  linkedBatchId?: number;
  /** Plan id and installment number (0 for the plan's discount). */
  planId?: number;
  planNo?: number;
  /** Forecast entries never count in balances. */
  forecast?: boolean;
  scheduleId?: number;
  /** Nominal date assigned by the schedule rule. */
  scheduleNominal?: string;
  /** Amount is undefined yet or an estimate. */
  unknownAmount?: boolean;
  estimated?: boolean;
}

export interface MockSplit {
  id: number;
  accountId: number;
  raw: number;
  /** Quantity in the account's currency when it is not the ledger's main one (raw is then the main value). */
  qty?: number;
  tagIds: number[];
  memo: string;
  /** none, cleared or reconciled. */
  reconcile: string;
  /** YYYY-MM-DD while reconciled. */
  reconcileDate?: string;
}
