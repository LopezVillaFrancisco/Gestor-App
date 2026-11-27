import type { QueryClient } from "@tanstack/react-query";
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  lazyRouteComponent,
  notFound,
  Outlet,
  redirect,
  useRouterState,
} from "@tanstack/react-router";
import { useEffect } from "react";
import { AppShell } from "@/components/layout/app-shell";
import { assistantContextQuery } from "@/features/assistant/api";
import { meQuery } from "@/features/auth/api";
import { budgetQuery, categoriesQuery } from "@/features/budget/api";
import { emergencyQuery } from "@/features/emergency/api";
import { homeQuery } from "@/features/home/api";
import {
  assetsQuery,
  brokersQuery,
  operationsQuery,
  portfolioQuery,
} from "@/features/investments/api";
import { projectionsQuery } from "@/features/projections/api";
import { settingsQuery } from "@/features/settings/api";
import { queryClient } from "@/lib/query-client";
import { supabase } from "@/lib/supabase";
import { NotFound, PageError, PageSkeleton } from "./routes/states";

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
  interface StaticDataRouteOption {
    /** Título de la pestaña del navegador. */
    title?: string;
  }
}

// ───────────── Raíz ─────────────

const rootRoute = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Root,
  notFoundComponent: NotFound,
});

function Root() {
  const title = useRouterState({
    select: (s) => s.matches.findLast((m) => m.staticData.title)?.staticData.title,
  });
  useEffect(() => {
    document.title = title ? `${title} · Finance Tracker` : "Finance Tracker";
  }, [title]);
  return <Outlet />;
}

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  staticData: { title: "Ingresar" },
  validateSearch: (s: Record<string, unknown>): { redirect?: string } => ({
    redirect: typeof s.redirect === "string" ? s.redirect : undefined,
  }),
  beforeLoad: async () => {
    const { data } = await supabase.auth.getSession();
    if (data.session) throw redirect({ to: "/" });
  },
  component: lazyRouteComponent(() => import("./routes/login"), "LoginPage"),
});

// ───────────── App (requiere sesión) ─────────────

/**
 * Layout sin path: todo lo que cuelga de acá exige sesión. La sesión se lee de localStorage (no
 * hay request). Que el usuario sea el autorizado lo decide la API en cada request.
 */
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "_app",
  beforeLoad: async ({ location }) => {
    const { data } = await supabase.auth.getSession();
    if (!data.session) {
      throw redirect({ to: "/login", search: { redirect: location.href } });
    }
    return { email: data.session.user.email ?? "" };
  },
  component: AppLayout,
});

function AppLayout() {
  const email = appRoute.useRouteContext({ select: (c) => c.email });
  return (
    <AppShell email={email}>
      <Outlet />
    </AppShell>
  );
}

/** Atajo para las rutas de la app: errores, carga y 404 se muestran adentro del shell. */
function page<const P extends string>(path: P, title: string) {
  return {
    getParentRoute: () => appRoute,
    path,
    staticData: { title },
    errorComponent: PageError,
    pendingComponent: PageSkeleton,
    notFoundComponent: NotFound,
  } as const;
}

const homeRoute = createRoute({
  ...page("/", "Inicio"),
  loader: ({ context }) => context.queryClient.ensureQueryData(homeQuery),
  component: lazyRouteComponent(() => import("./routes/home"), "HomePage"),
});

const investmentsRoute = createRoute({
  ...page("/inversiones", "Inversiones"),
  loader: ({ context: { queryClient: qc } }) =>
    Promise.all([
      qc.ensureQueryData(portfolioQuery),
      qc.ensureQueryData(assetsQuery),
      qc.ensureQueryData(brokersQuery),
    ]),
  component: lazyRouteComponent(() => import("./routes/investments"), "InvestmentsPage"),
});

const assetRoute = createRoute({
  ...page("/inversiones/$id", "Detalle del activo"),
  loader: async ({ context: { queryClient: qc }, params }) => {
    const [portfolio, assets] = await Promise.all([
      qc.ensureQueryData(portfolioQuery),
      qc.ensureQueryData(assetsQuery),
      qc.ensureQueryData(brokersQuery),
      qc.ensureQueryData(operationsQuery(params.id)),
    ]);
    if (
      !portfolio.holdings.some((h) => h.id === params.id) ||
      !assets.some((a) => a.id === params.id)
    ) {
      throw notFound();
    }
  },
  component: lazyRouteComponent(() => import("./routes/investments"), "AssetPage"),
});

const assetsRoute = createRoute({
  ...page("/inversiones/activos", "Activos y objetivos"),
  loader: ({ context: { queryClient: qc } }) =>
    Promise.all([qc.ensureQueryData(assetsQuery), qc.ensureQueryData(settingsQuery)]),
  component: lazyRouteComponent(() => import("./routes/investments"), "AssetsPage"),
});

const operationsRoute = createRoute({
  ...page("/inversiones/operaciones", "Operaciones"),
  loader: ({ context: { queryClient: qc } }) =>
    Promise.all([
      qc.ensureQueryData(operationsQuery()),
      qc.ensureQueryData(assetsQuery),
      qc.ensureQueryData(brokersQuery),
    ]),
  component: lazyRouteComponent(() => import("./routes/investments"), "OperationsPage"),
});

const MONTH_RE = /^\d{4}-(0[1-9]|1[0-2])$/;

const budgetRoute = createRoute({
  ...page("/presupuesto", "Presupuesto"),
  // ?mes=AAAA-MM. Un valor inválido se ignora y se muestra el mes actual.
  validateSearch: (s: Record<string, unknown>): { mes?: string } => ({
    mes: typeof s.mes === "string" && MONTH_RE.test(s.mes) ? s.mes : undefined,
  }),
  // Sin await: la vista tiene su propio skeleton y, al cambiar de mes, sigue mostrando el anterior
  // mientras llega el nuevo (si el loader esperara, cada cambio de mes mostraría la carga completa).
  loader: ({ context, location }) => {
    const { mes } = location.search as { mes?: string };
    void context.queryClient.prefetchQuery(budgetQuery(mes));
  },
  component: lazyRouteComponent(() => import("./routes/budget"), "BudgetPage"),
});

const categoriesRoute = createRoute({
  ...page("/presupuesto/categorias", "Categorías"),
  loader: ({ context }) => context.queryClient.ensureQueryData(categoriesQuery),
  component: lazyRouteComponent(() => import("./routes/budget"), "CategoriesPage"),
});

const emergencyRoute = createRoute({
  ...page("/colchon", "Colchón"),
  loader: ({ context }) => context.queryClient.ensureQueryData(emergencyQuery),
  component: lazyRouteComponent(() => import("./routes/emergency"), "EmergencyPage"),
});

const projectionsRoute = createRoute({
  ...page("/proyecciones", "Proyecciones"),
  loader: ({ context }) => context.queryClient.ensureQueryData(projectionsQuery),
  component: lazyRouteComponent(() => import("./routes/projections"), "ProjectionsPage"),
});

const assistantRoute = createRoute({
  ...page("/asistente", "Asistente"),
  loader: ({ context }) => context.queryClient.ensureQueryData(assistantContextQuery),
  component: lazyRouteComponent(() => import("./routes/assistant"), "AssistantPage"),
});

const settingsRoute = createRoute({
  ...page("/ajustes", "Ajustes"),
  loader: ({ context: { queryClient: qc } }) =>
    Promise.all([qc.ensureQueryData(meQuery), qc.ensureQueryData(settingsQuery)]),
  component: lazyRouteComponent(() => import("./routes/settings"), "SettingsPage"),
});

// Cada pantalla es un chunk aparte (lazyRouteComponent): el bundle inicial solo trae el shell, y
// como el preload corre al pasar el mouse por un link, el código llega junto con los datos.
const routeTree = rootRoute.addChildren([
  loginRoute,
  appRoute.addChildren([
    homeRoute,
    investmentsRoute,
    assetsRoute,
    operationsRoute,
    assetRoute,
    budgetRoute,
    categoriesRoute,
    emergencyRoute,
    projectionsRoute,
    assistantRoute,
    settingsRoute,
  ]),
]);

export const router = createRouter({
  routeTree,
  context: { queryClient },
  // Al pasar el mouse por un link se corre su loader: los datos suelen estar antes del click.
  defaultPreload: "intent",
  // La caché la maneja TanStack Query; el router siempre le pregunta a ella.
  defaultPreloadStaleTime: 0,
  // El skeleton aparece solo si la carga tarda, y una vez visible dura lo suficiente para no parpadear.
  defaultPendingMs: 250,
  defaultPendingMinMs: 300,
  scrollRestoration: true,
});
