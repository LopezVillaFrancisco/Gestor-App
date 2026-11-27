import { Link, type ErrorComponentProps } from "@tanstack/react-router";
import { Compass } from "lucide-react";
import { EmptyState, ErrorState } from "@/components/feedback/states";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/lib/api";

/** Se muestra mientras corre el loader de una sección (después de un breve delay, sin flashes). */
export function PageSkeleton() {
  return (
    <div aria-busy="true" aria-label="Cargando">
      <div className="mb-7 grid gap-2">
        <Skeleton className="h-7 w-44 rounded-lg" />
        <Skeleton className="h-4 w-64 rounded-lg" />
      </div>
      <div className="mb-5 grid grid-cols-2 gap-3 sm:grid-cols-3">
        {Array.from({ length: 3 }).map((_, i) => (
          <Skeleton key={i} className="h-28 rounded-[var(--radius-card)]" />
        ))}
      </div>
      <div className="grid gap-5 lg:grid-cols-[1.3fr_1fr]">
        <Skeleton className="h-80 rounded-[var(--radius-card)]" />
        <Skeleton className="h-80 rounded-[var(--radius-card)]" />
      </div>
    </div>
  );
}

export function PageError({ error, reset }: ErrorComponentProps) {
  const rateLimited = error instanceof ApiError && error.status === 429;
  const network = error instanceof ApiError && error.code === "NETWORK";
  return (
    <div className="card-surface mt-6">
      <ErrorState
        title={rateLimited ? "Vas muy rápido" : "No pudimos cargar esta sección"}
        description={
          rateLimited || network
            ? error.message
            : "Puede ser un problema de conexión con la API. Reintentá en unos segundos."
        }
        onRetry={reset}
      />
    </div>
  );
}

export function NotFound() {
  return (
    <div className="grid min-h-[60dvh] place-items-center px-4">
      <div className="card-surface w-full max-w-sm">
        <EmptyState
          icon={Compass}
          title="No encontramos esta página"
          description="Puede que el link esté mal o que el dato ya no exista."
          action={
            <Button asChild>
              <Link to="/">Volver al inicio</Link>
            </Button>
          }
        />
      </div>
    </div>
  );
}
