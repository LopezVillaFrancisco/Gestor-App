import { Monitor, Moon, Sun } from "lucide-react";
import { useTheme } from "next-themes";
import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

/** Alterna sistema → claro → oscuro. */
export function ThemeToggle() {
  const { theme, setTheme } = useTheme();
  // Evita mismatch de hidratación: el tema solo se conoce en el cliente.
  const mounted = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  const current = mounted ? (theme ?? "system") : "system";
  const next = current === "system" ? "light" : current === "light" ? "dark" : "system";
  const Icon = current === "light" ? Sun : current === "dark" ? Moon : Monitor;
  const labels = { system: "sistema", light: "claro", dark: "oscuro" } as const;

  return (
    <button
      type="button"
      onClick={() => setTheme(next)}
      aria-label={`Tema: ${labels[current as keyof typeof labels] ?? "sistema"}. Cambiar a ${labels[next]}`}
      className="grid size-10 place-items-center rounded-xl text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
    >
      <Icon aria-hidden className="size-[18px]" />
    </button>
  );
}
