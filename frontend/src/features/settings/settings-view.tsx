import { ChevronRight, LifeBuoy, LogOut, ShieldCheck, Tags, Target, Wallet } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { Field } from "@/components/forms/field";
import { PageHeader, Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { signOut } from "@/features/auth/api";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { saveProfile } from "./api";

const LINKS = [
  {
    to: "/inversiones/activos",
    icon: Target,
    title: "Activos, objetivos y ratios",
    desc: "Distribución objetivo, umbral de alerta y cambios de ratio",
  },
  { to: "/presupuesto/categorias", icon: Tags, title: "Categorías", desc: "Ingresos y gastos" },
  {
    to: "/presupuesto",
    hash: "reparto",
    icon: Wallet,
    title: "Regla de reparto y promedio",
    desc: "Gastos / inversiones / colchón y ventana de N meses",
  },
  {
    to: "/colchon",
    hash: "config",
    icon: LifeBuoy,
    title: "Colchón",
    desc: "Meses objetivo, dónde está y prioridad",
  },
] as const;

export function SettingsView({
  profile,
  email,
}: {
  profile: { riskProfile: string; horizon: string };
  email: string;
}) {
  const [v, setV] = useState(profile);
  const save = useApiMutation(saveProfile, { successMessage: "Perfil guardado" });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};

  return (
    <>
      <PageHeader title="Ajustes" />
      <div className="grid gap-5 lg:grid-cols-2">
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          <Section
            id="perfil"
            title="Perfil de inversor"
            description="Se incluye en el contexto que recibe el asistente."
          >
            <form
              className="grid gap-4"
              onSubmit={(e) => {
                e.preventDefault();
                save.mutate(v);
              }}
            >
              <Field label="Perfil de riesgo" error={fe.riskProfile?.[0]}>
                {(p) => (
                  <Input
                    {...p}
                    value={v.riskProfile}
                    onChange={(e) => setV((s) => ({ ...s, riskProfile: e.target.value }))}
                  />
                )}
              </Field>
              <Field label="Horizonte" error={fe.horizon?.[0]}>
                {(p) => (
                  <Input
                    {...p}
                    value={v.horizon}
                    onChange={(e) => setV((s) => ({ ...s, horizon: e.target.value }))}
                  />
                )}
              </Field>
              <Button type="submit" variant="outline" disabled={save.isPending}>
                {save.isPending ? "Guardando…" : "Guardar perfil"}
              </Button>
            </form>
          </Section>

          <Section id="seguridad" title="Seguridad">
            <p className="flex items-start gap-2 text-sm">
              <ShieldCheck aria-hidden className="mt-0.5 size-4 shrink-0 text-gain" />
              <span>
                Sesión de <span className="font-semibold">{email}</span>.
              </span>
            </p>
            <Button variant="outline" className="mt-4" onClick={() => void signOut()}>
              <LogOut aria-hidden /> Cerrar sesión
            </Button>
          </Section>
        </div>

        <Section id="accesos" title="Configuración de cada sección" bodyClassName="-mx-2">
          <ul className="divide-y divide-border">
            {LINKS.map((l) => (
              <li key={l.title}>
                <Link
                  to={l.to}
                  hash={"hash" in l ? l.hash : undefined}
                  className="group flex items-center gap-3 rounded-2xl px-2 py-3 transition-colors hover:bg-muted/60"
                >
                  <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent text-accent-foreground">
                    <l.icon aria-hidden className="size-5" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block font-semibold">{l.title}</span>
                    <span className="block truncate text-xs text-muted-foreground">{l.desc}</span>
                  </span>
                  <ChevronRight
                    aria-hidden
                    className="size-4 text-muted-foreground transition-transform group-hover:translate-x-0.5"
                  />
                </Link>
              </li>
            ))}
          </ul>
        </Section>
      </div>
    </>
  );
}
