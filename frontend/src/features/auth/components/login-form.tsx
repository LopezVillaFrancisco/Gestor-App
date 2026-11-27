import { useNavigate } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { useState } from "react";
import { z } from "zod";
import { Notice } from "@/components/feedback/states";
import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { signIn } from "../api";

const loginSchema = z.object({
  email: z.email("Ingresá un email válido").transform((v) => v.trim().toLowerCase()),
  password: z.string().min(8, "La contraseña tiene al menos 8 caracteres").max(200),
});

export function LoginForm({ redirect }: { redirect?: string }) {
  const navigate = useNavigate();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const parsed = loginSchema.safeParse({
      email: form.get("email"),
      password: form.get("password"),
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "Revisá los datos.");
      return;
    }
    setPending(true);
    setError(null);
    const err = await signIn(parsed.data.email, parsed.data.password);
    setPending(false);
    if (err) {
      setError(err);
      return;
    }
    // Solo rutas internas: un ?redirect= armado no puede mandar a otro sitio.
    const to = redirect?.startsWith("/") && !redirect.startsWith("//") ? redirect : "/";
    await navigate({ to, replace: true });
  }

  return (
    <form onSubmit={onSubmit} className="grid gap-4" noValidate>
      <Field label="Email">
        {(p) => (
          <Input {...p} name="email" type="email" autoComplete="email" required inputMode="email" />
        )}
      </Field>
      <Field label="Contraseña">
        {(p) => (
          <Input
            {...p}
            name="password"
            type="password"
            autoComplete="current-password"
            required
            minLength={8}
          />
        )}
      </Field>
      {error ? <Notice tone="danger">{error}</Notice> : null}
      <Button type="submit" size="lg" disabled={pending} className="mt-1 w-full">
        {pending ? <Loader2 aria-hidden className="animate-spin" /> : null}
        {pending ? "Ingresando…" : "Ingresar"}
      </Button>
    </form>
  );
}
