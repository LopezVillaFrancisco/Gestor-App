import { useSuspenseQuery } from "@tanstack/react-query";
import { getRouteApi } from "@tanstack/react-router";
import { PageHeader } from "@/components/layout/section";
import { categoriesQuery } from "@/features/budget/api";
import { BudgetView } from "@/features/budget/components/budget-view";
import { CategoriesManager } from "@/features/budget/components/categories-manager";
import { BackLink } from "./back-link";

const budgetRoute = getRouteApi("/_app/presupuesto");

export function BudgetPage() {
  const { mes } = budgetRoute.useSearch();
  return <BudgetView month={mes} />;
}

export function CategoriesPage() {
  const { data: categories } = useSuspenseQuery(categoriesQuery);
  return (
    <>
      <BackLink to="/presupuesto" label="Presupuesto" />
      <PageHeader title="Categorías" description="Organizá tus ingresos y gastos a tu manera." />
      <CategoriesManager categories={categories} />
    </>
  );
}
