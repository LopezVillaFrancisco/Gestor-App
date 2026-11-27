import { motion } from "framer-motion";
import { Loader2, LogOut, Settings } from "lucide-react";
import { Link, useRouterState } from "@tanstack/react-router";
import { signOut } from "@/features/auth/api";
import { cn } from "@/lib/utils";
import { isActive, NAV } from "./nav";
import { ThemeToggle } from "./theme-toggle";

function Logo() {
  return (
    <span className="flex items-center gap-2 font-bold tracking-tight">
      <span
        aria-hidden
        className="grid size-8 place-items-center rounded-xl bg-primary text-sm text-primary-foreground shadow-[var(--shadow-hero)]"
      >
        F
      </span>
      <span>Finance Tracker</span>
    </span>
  );
}

/** Indicador dentro de cada link del menú mientras su sección carga (siempre montado: sin saltos de layout). */
function PendingHint({ href, className }: { href: string; className?: string }) {
  // Mientras corre el loader de la ruta nueva, el router queda en "pending" con la location destino.
  const pending = useRouterState({
    select: (s) => s.status === "pending" && isActive(s.location.pathname, href),
  });
  return (
    <Loader2
      aria-hidden
      className={cn(
        "size-3.5 animate-spin text-primary transition-opacity",
        pending ? "opacity-100 delay-100" : "opacity-0",
        className,
      )}
    />
  );
}

export function AppShell({ children, email }: { children: React.ReactNode; email: string }) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  return (
    <div className="min-h-dvh md:grid md:grid-cols-[248px_1fr]">
      <a
        href="#contenido"
        className="sr-only z-50 rounded-lg bg-primary px-3 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3"
      >
        Saltar al contenido
      </a>

      {/* Sidebar desktop */}
      <aside className="sticky top-0 hidden h-dvh flex-col border-r bg-card/60 px-4 py-6 backdrop-blur md:flex">
        <Link to="/" className="mb-8 px-2">
          <Logo />
        </Link>
        <nav aria-label="Principal" className="flex flex-col gap-1">
          {NAV.map((item) => {
            const active = isActive(pathname, item.href);
            return (
              <Link
                key={item.href}
                to={item.href}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "relative flex h-11 items-center gap-3 rounded-xl px-3 text-sm font-semibold transition-colors",
                  active
                    ? "text-primary"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground",
                )}
              >
                {active ? (
                  <motion.span
                    layoutId="sidebar-active"
                    className="absolute inset-0 rounded-xl bg-accent"
                    transition={{ type: "spring", stiffness: 500, damping: 40 }}
                  />
                ) : null}
                <item.icon aria-hidden className="relative size-[18px]" />
                <span className="relative">{item.label}</span>
                <PendingHint href={item.href} className="relative ml-auto" />
              </Link>
            );
          })}
        </nav>
        <div className="mt-auto flex items-center justify-between gap-2 border-t pt-4">
          <p className="truncate px-2 text-xs text-muted-foreground" title={email}>
            {email}
          </p>
          <div className="flex items-center">
            <ThemeToggle />
            <button
              type="button"
              onClick={() => void signOut()}
              aria-label="Cerrar sesión"
              className="grid size-10 place-items-center rounded-xl text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <LogOut aria-hidden className="size-[18px]" />
            </button>
          </div>
        </div>
      </aside>

      <div className="flex min-w-0 flex-col">
        {/* Header mobile */}
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-transparent bg-background/80 px-4 backdrop-blur-lg md:hidden">
          <Link to="/">
            <Logo />
          </Link>
          <div className="flex items-center">
            <ThemeToggle />
            <Link
              to="/ajustes"
              aria-label="Ajustes"
              className="grid size-10 place-items-center rounded-xl text-muted-foreground hover:bg-muted"
            >
              <Settings aria-hidden className="size-[18px]" />
            </Link>
          </div>
        </header>

        <main
          id="contenido"
          className="mx-auto w-full max-w-6xl flex-1 px-4 pt-4 pb-28 sm:px-6 md:px-10 md:pt-10 md:pb-12"
        >
          {children}
        </main>
      </div>

      {/* Navegación inferior tipo app (mobile) */}
      <nav
        aria-label="Principal"
        className="safe-bottom fixed inset-x-0 bottom-0 z-40 border-t bg-card/90 backdrop-blur-xl md:hidden"
      >
        <ul className="mx-auto grid max-w-md grid-cols-5">
          {NAV.filter((i) => i.mobile).map((item) => {
            const active = isActive(pathname, item.href);
            return (
              <li key={item.href}>
                <Link
                  to={item.href}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    "relative flex h-16 flex-col items-center justify-center gap-1 text-[11px] font-semibold transition-colors",
                    active ? "text-primary" : "text-muted-foreground",
                  )}
                >
                  {active ? (
                    <motion.span
                      layoutId="bottom-active"
                      className="absolute top-0 h-[3px] w-8 rounded-b-full bg-primary"
                      transition={{ type: "spring", stiffness: 500, damping: 40 }}
                    />
                  ) : null}
                  <item.icon aria-hidden className="size-[22px]" strokeWidth={active ? 2.4 : 2} />
                  {item.short}
                  <PendingHint href={item.href} className="absolute top-2 right-[calc(50%-20px)]" />
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
    </div>
  );
}
