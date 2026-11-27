export type CategoryDTO = {
  id: string;
  name: string;
  kind: "INCOME" | "EXPENSE";
  color: string;
  archived: boolean;
  entriesCount: number;
};

export type EntryDTO = {
  id: string;
  date: string;
  amount: string;
  currency: "ARS" | "USD";
  fxRate: string;
  amountUsd: string;
  amountArs: string;
  categoryId: string;
  kind: "INCOME" | "EXPENSE";
  note: string | null;
};

export type M2 = { ars: string; usd: string };

export type BudgetDTO = {
  month: string;
  currentMonth: string;
  mep: string | null;
  summary: {
    income: M2;
    expense: M2;
    savings: M2;
    savingsRate: string;
    expenseByCategory: { categoryId: string; ars: string; usd: string; pct: string }[];
  };
  split: {
    spend: M2;
    invest: M2;
    emergency: M2;
    effective: { spendPct: string; investPct: string; emergencyPct: string };
    prioritized: boolean;
  };
  rule: { spendPct: string; investPct: string; emergencyPct: string };
  average: { avgUsd: string; avgArs: string; months: string[]; window: number };
  series: { month: string; income: M2; expense: M2; savings: M2 }[];
  entries: EntryDTO[];
  categories: CategoryDTO[];
};
