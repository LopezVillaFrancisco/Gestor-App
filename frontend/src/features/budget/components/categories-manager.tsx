import { Archive, ArchiveRestore, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { Field, Segmented } from "@/components/forms/field";
import { FormSheet } from "@/components/layout/form-sheet";
import { Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { cn } from "@/lib/utils";
import { saveCategory, deleteCategory, setCategoryArchived } from "../api";
import type { CategoryDTO } from "../types";

// Mismos tonos que la paleta categórica validada (+ un neutro)
const SWATCHES = [
  "#4f46e5",
  "#eb6834",
  "#1baf7a",
  "#eda100",
  "#e87ba4",
  "#2a78d6",
  "#7b7bf0",
  "#8a8aa8",
];

export function CategoriesManager({ categories }: { categories: CategoryDTO[] }) {
  const [editing, setEditing] = useState<CategoryDTO | { kind: "INCOME" | "EXPENSE" } | null>(null);
  const archive = useApiMutation(setCategoryArchived);
  const remove = useApiMutation(deleteCategory, {
    successMessage: "Categoría eliminada",
  });

  return (
    <div className="grid gap-5 lg:grid-cols-2">
      {(["EXPENSE", "INCOME"] as const).map((kind) => (
        <Section
          key={kind}
          id={`cat-${kind}`}
          title={kind === "EXPENSE" ? "Gastos" : "Ingresos"}
          action={
            <Button size="sm" variant="outline" onClick={() => setEditing({ kind })}>
              <Plus aria-hidden /> Agregar
            </Button>
          }
        >
          <ul className="-mx-2 divide-y divide-border">
            {categories
              .filter((c) => c.kind === kind)
              .map((c) => (
                <li
                  key={c.id}
                  className={cn("flex items-center gap-3 px-2 py-2.5", c.archived && "opacity-55")}
                >
                  <span
                    aria-hidden
                    className="size-3 rounded-full"
                    style={{ background: c.color }}
                  />
                  <span className="flex-1 font-semibold">
                    {c.name}
                    {c.archived ? (
                      <span className="ml-1.5 text-xs font-medium text-muted-foreground">
                        (archivada)
                      </span>
                    ) : null}
                  </span>
                  <span className="num text-xs text-muted-foreground">{c.entriesCount} mov.</span>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Editar ${c.name}`}
                    onClick={() => setEditing(c)}
                  >
                    <Pencil aria-hidden />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={c.archived ? `Desarchivar ${c.name}` : `Archivar ${c.name}`}
                    onClick={() => archive.mutate({ id: c.id, archived: !c.archived })}
                  >
                    {c.archived ? <ArchiveRestore aria-hidden /> : <Archive aria-hidden />}
                  </Button>
                  {c.entriesCount === 0 ? (
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Eliminar ${c.name}`}
                      onClick={() => remove.mutate({ id: c.id })}
                    >
                      <Trash2 aria-hidden />
                    </Button>
                  ) : null}
                </li>
              ))}
          </ul>
        </Section>
      ))}

      <FormSheet
        open={editing !== null}
        onOpenChange={(o) => !o && setEditing(null)}
        title={editing && "id" in editing ? "Editar categoría" : "Nueva categoría"}
      >
        {editing ? <CategoryForm initial={editing} onDone={() => setEditing(null)} /> : null}
      </FormSheet>
    </div>
  );
}

function CategoryForm({
  initial,
  onDone,
}: {
  initial: CategoryDTO | { kind: "INCOME" | "EXPENSE" };
  onDone: () => void;
}) {
  const existing = "id" in initial ? initial : null;
  const [v, setV] = useState({
    name: existing?.name ?? "",
    kind: initial.kind,
    color: existing?.color ?? SWATCHES[0]!,
  });
  const save = useApiMutation(saveCategory, {
    successMessage: existing ? "Categoría actualizada" : "Categoría creada",
    onSuccess: onDone,
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};

  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ ...(existing ? { id: existing.id } : {}), ...v });
      }}
    >
      <Segmented
        name="Tipo"
        value={v.kind}
        onChange={(k) => setV((s) => ({ ...s, kind: k }))}
        options={[
          { value: "EXPENSE", label: "Gasto" },
          { value: "INCOME", label: "Ingreso" },
        ]}
      />
      <Field label="Nombre" error={fe.name?.[0]}>
        {(f) => (
          <Input
            {...f}
            autoFocus
            value={v.name}
            onChange={(e) => setV((s) => ({ ...s, name: e.target.value }))}
            placeholder="Gimnasio"
          />
        )}
      </Field>
      <fieldset>
        <legend className="mb-2 text-label">Color</legend>
        <div className="flex flex-wrap gap-2">
          {SWATCHES.map((c) => (
            <button
              key={c}
              type="button"
              aria-label={`Color ${c}`}
              aria-pressed={v.color === c}
              onClick={() => setV((s) => ({ ...s, color: c }))}
              className={cn(
                "size-9 rounded-full ring-offset-2 ring-offset-card transition-shadow",
                v.color === c ? "ring-2 ring-foreground" : "hover:ring-2 hover:ring-border",
              )}
              style={{ background: c }}
            />
          ))}
        </div>
      </fieldset>
      <Button type="submit" size="lg" disabled={save.isPending}>
        {save.isPending ? "Guardando…" : existing ? "Guardar cambios" : "Crear categoría"}
      </Button>
    </form>
  );
}
