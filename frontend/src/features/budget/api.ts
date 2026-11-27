import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { BudgetDTO, CategoryDTO } from "./types";

export { saveBudgetSettings } from "@/features/settings/api";

/** Presupuesto de un mes (AAAA-MM). Sin mes: el actual en hora de Argentina. */
export const budgetQuery = (month?: string) =>
  queryOptions({
    queryKey: ["budget", month ?? "current"],
    queryFn: ({ signal }) => api.get<BudgetDTO>("/v1/budget", { month }, signal),
    staleTime: 30_000,
  });

export const categoriesQuery = queryOptions({
  queryKey: ["categories"],
  queryFn: ({ signal }) => api.get<CategoryDTO[]>("/v1/budget/categories", undefined, signal),
});

export type EntryInput = {
  date: string;
  amount: string;
  currency: "ARS" | "USD";
  categoryId: string;
  note?: string;
  /** Vacío: el servidor usa el MEP de esa fecha. */
  fxRate?: string;
};

export const createEntry = (input: EntryInput) =>
  api.post<{ id: string }>("/v1/budget/entries", input);
export const updateEntry = ({ id, ...input }: EntryInput & { id: string }) =>
  api.put<{ id: string }>(`/v1/budget/entries/${id}`, input);
export const deleteEntry = ({ id }: { id: string }) => api.delete(`/v1/budget/entries/${id}`);

export type CategoryInput = { name: string; kind: "INCOME" | "EXPENSE"; color: string };

export const createCategory = (input: CategoryInput) =>
  api.post<{ id: string }>("/v1/budget/categories", input);
export const updateCategory = ({ id, ...input }: CategoryInput & { id: string }) =>
  api.put<{ id: string }>(`/v1/budget/categories/${id}`, input);
export const setCategoryArchived = ({ id, archived }: { id: string; archived: boolean }) =>
  api.patch(`/v1/budget/categories/${id}/archive`, { archived });
export const deleteCategory = ({ id }: { id: string }) => api.delete(`/v1/budget/categories/${id}`);

export const saveRule = (input: { spendPct: string; investPct: string; emergencyPct: string }) =>
  api.put("/v1/budget/rule", input);

/** Alta o edición según venga `id` (el mismo formulario sirve para las dos). */
export const saveEntry = ({ id, ...input }: EntryInput & { id?: string }) =>
  id ? updateEntry({ id, ...input }) : createEntry(input);
export const saveCategory = ({ id, ...input }: CategoryInput & { id?: string }) =>
  id ? updateCategory({ id, ...input }) : createCategory(input);
