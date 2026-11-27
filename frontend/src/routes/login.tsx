import { getRouteApi } from "@tanstack/react-router";
import { LoginForm } from "@/features/auth/components/login-form";

const loginRoute = getRouteApi("/login");

export function LoginPage() {
  const { redirect } = loginRoute.useSearch();
  return (
    <main className="relative grid min-h-dvh place-items-center overflow-hidden px-4 py-10">
      {/* Fondo: halo índigo suave */}
      <div
        aria-hidden
        className="pointer-events-none absolute -top-40 left-1/2 h-[480px] w-[720px] -translate-x-1/2 rounded-full bg-primary/15 blur-3xl"
      />
      <div className="relative w-full max-w-sm">
        <div className="mb-8 flex flex-col items-center text-center">
          <span className="grid size-12 place-items-center rounded-2xl bg-primary text-lg font-bold text-primary-foreground shadow-[var(--shadow-hero)]">
            F
          </span>
          <p className="mt-3 text-lg font-bold tracking-tight">Finance Tracker</p>
          <p className="text-sm text-muted-foreground">Tus finanzas, en un solo lugar</p>
        </div>
        <div className="card-surface p-6">
          <h1 className="text-lg font-bold">Ingresar</h1>
          <p className="mt-1 mb-5 text-sm text-muted-foreground">
            Entrá con tu email y contraseña.
          </p>
          <LoginForm redirect={redirect} />
        </div>
      </div>
    </main>
  );
}
