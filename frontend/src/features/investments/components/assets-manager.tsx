import {
  Archive,
  ArchiveRestore,
  Layers,
  MoreHorizontal,
  Pencil,
  Plus,
  Trash2,
} from "lucide-react";
import { useMemo, useState } from "react";
import { EmptyState, Notice } from "@/components/feedback/states";
import { Field, NativeSelect } from "@/components/forms/field";
import { FormSheet } from "@/components/layout/form-sheet";
import { Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { todayAR } from "@/lib/dates";
import { formatDate, formatNumber, formatQty } from "@/lib/format";
import { cn } from "@/lib/utils";
import { ASSET_TYPE_LABEL } from "../labels";
import {
  addRatioChange,
  deleteAsset,
  deleteRatioChange,
  saveInvestmentSettings,
  saveTargets,
  setAssetArchived,
} from "../api";
import type { AssetDTO } from "../types";
import { AssetForm } from "./asset-form";
import { AssetAvatar } from "./holdings-list";

export function AssetsManager({
  assets,
  driftThresholdPts,
}: {
  assets: AssetDTO[];
  driftThresholdPts: string;
}) {
  const [editing, setEditing] = useState<AssetDTO | "new" | null>(null);
  const archive = useApiMutation(setAssetArchived);
  const remove = useApiMutation(deleteAsset, {
    successMessage: "Activo eliminado",
  });
  const active = assets.filter((a) => !a.archived);

  return (
    <div className="grid gap-5 lg:grid-cols-2">
      <Section
        id="activos"
        title="Activos"
        action={
          <Button size="sm" onClick={() => setEditing("new")}>
            <Plus aria-hidden /> Agregar
          </Button>
        }
        className="lg:row-span-2"
      >
        {assets.length === 0 ? (
          <EmptyState
            icon={Layers}
            title="Agregá tu primer activo"
            description="CEDEARs, acciones, ETFs o cripto. Para CEDEARs guardamos el subyacente y el ratio."
            action={<Button onClick={() => setEditing("new")}>Agregar activo</Button>}
          />
        ) : (
          <ul className="-mx-2 divide-y divide-border">
            {assets.map((a) => (
              <li
                key={a.id}
                className={cn("flex items-center gap-3 px-2 py-3", a.archived && "opacity-60")}
              >
                <AssetAvatar symbol={a.symbol} color={a.color} />
                <div className="min-w-0 flex-1">
                  <p className="font-semibold">
                    {a.symbol}{" "}
                    {a.archived ? (
                      <span className="text-xs font-medium text-muted-foreground">(archivado)</span>
                    ) : null}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">
                    {ASSET_TYPE_LABEL[a.type]} · {a.name}
                    {a.type === "CEDEAR" && a.cedearRatio
                      ? ` · ${formatQty(a.cedearRatio)}:1 ${a.underlyingSymbol}`
                      : ""}
                  </p>
                </div>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon" aria-label={`Acciones para ${a.symbol}`}>
                      <MoreHorizontal aria-hidden />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onSelect={() => setEditing(a)}>
                      <Pencil aria-hidden /> Editar
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      onSelect={() => archive.mutate({ id: a.id, archived: !a.archived })}
                    >
                      {a.archived ? <ArchiveRestore aria-hidden /> : <Archive aria-hidden />}
                      {a.archived ? "Desarchivar" : "Archivar"}
                    </DropdownMenuItem>
                    {a.operationsCount === 0 ? (
                      <DropdownMenuItem
                        variant="destructive"
                        onSelect={() => remove.mutate({ id: a.id })}
                      >
                        <Trash2 aria-hidden /> Eliminar
                      </DropdownMenuItem>
                    ) : null}
                  </DropdownMenuContent>
                </DropdownMenu>
              </li>
            ))}
          </ul>
        )}
      </Section>

      {active.length > 0 ? <TargetsEditor assets={active} /> : null}
      <div className="grid content-start gap-5">
        {active.some((a) => a.type === "CEDEAR") ? (
          <RatioChanges assets={active.filter((a) => a.type === "CEDEAR")} />
        ) : null}
        <DriftSetting value={driftThresholdPts} />
      </div>

      <FormSheet
        open={editing !== null}
        onOpenChange={(o) => !o && setEditing(null)}
        title={editing === "new" ? "Agregar activo" : "Editar activo"}
      >
        {editing !== null ? (
          <AssetForm
            initial={editing === "new" ? undefined : editing}
            existing={assets.map((a) => a.symbol)}
            onDone={() => setEditing(null)}
          />
        ) : null}
      </FormSheet>
    </div>
  );
}

function TargetsEditor({ assets }: { assets: AssetDTO[] }) {
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      assets.map((a) => [a.id, Number(a.targetPct) > 0 ? String(Number(a.targetPct)) : ""]),
    ),
  );
  const total = useMemo(
    () => Object.values(values).reduce((s, v) => s + (Number(v.replace(",", ".")) || 0), 0),
    [values],
  );
  const save = useApiMutation(saveTargets, {
    successMessage: "Objetivo guardado",
  });
  const ok = Math.abs(total - 100) < 0.01 || total === 0;

  return (
    <Section
      id="objetivo"
      title="Distribución objetivo"
      description="Porcentaje de la cartera que querés en cada activo."
    >
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(assets.map((a) => ({ assetId: a.id, targetPct: values[a.id] || "0" })));
        }}
      >
        {assets.map((a) => (
          <div key={a.id} className="flex items-center gap-3">
            <label
              htmlFor={`t-${a.id}`}
              className="flex flex-1 items-center gap-2 text-sm font-semibold"
            >
              <span aria-hidden className="size-2.5 rounded-full" style={{ background: a.color }} />
              {a.symbol}
            </label>
            <div className="relative w-28">
              <Input
                id={`t-${a.id}`}
                inputMode="decimal"
                value={values[a.id] ?? ""}
                placeholder="0"
                onChange={(e) => setValues((s) => ({ ...s, [a.id]: e.target.value }))}
                className="num pr-8 text-right"
              />
              <span
                aria-hidden
                className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 text-sm text-muted-foreground"
              >
                %
              </span>
            </div>
          </div>
        ))}
        <div
          className={cn(
            "num flex items-center justify-between rounded-xl px-3 py-2 text-sm font-semibold",
            ok ? "bg-gain-soft text-gain" : "bg-warning-soft text-warning",
          )}
          aria-live="polite"
        >
          <span>Total</span>
          <span>
            {formatNumber(total, 0, 2)}%{" "}
            {ok ? "✓" : `(faltan ${formatNumber(100 - total, 0, 2)} pts)`}
          </span>
        </div>
        <Button type="submit" disabled={!ok || save.isPending}>
          {save.isPending ? "Guardando…" : "Guardar objetivo"}
        </Button>
      </form>
    </Section>
  );
}

function RatioChanges({ assets }: { assets: AssetDTO[] }) {
  const [v, setV] = useState({
    assetId: assets[0]!.id,
    effectiveDate: todayAR(),
    oldRatio: assets[0]!.cedearRatio ?? "",
    newRatio: "",
  });
  const add = useApiMutation(addRatioChange, {
    successMessage: "Cambio de ratio registrado",
    onSuccess: () => setV((s) => ({ ...s, newRatio: "" })),
  });
  const del = useApiMutation(deleteRatioChange, {
    successMessage: "Cambio eliminado",
  });
  const fe = add.error instanceof ApiError ? (add.error.fieldErrors ?? {}) : {};
  const history = assets.flatMap((a) => a.ratioChanges.map((r) => ({ ...r, symbol: a.symbol })));

  return (
    <Section
      id="ratios"
      title="Cambios de ratio"
      description="Cuando BYMA cambia el ratio de un CEDEAR, tu cantidad se ajusta sin cambiar el costo total."
    >
      <form
        className="grid grid-cols-2 gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          add.mutate(v);
        }}
      >
        <Field label="CEDEAR" className="col-span-2 sm:col-span-1">
          {(f) => (
            <NativeSelect
              {...f}
              value={v.assetId}
              onChange={(e) => {
                const a = assets.find((x) => x.id === e.target.value);
                setV((s) => ({ ...s, assetId: e.target.value, oldRatio: a?.cedearRatio ?? "" }));
              }}
            >
              {assets.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.symbol}
                </option>
              ))}
            </NativeSelect>
          )}
        </Field>
        <Field
          label="Vigente desde"
          error={fe.effectiveDate?.[0]}
          className="col-span-2 sm:col-span-1"
        >
          {(f) => (
            <Input
              {...f}
              type="date"
              value={v.effectiveDate}
              onChange={(e) => setV((s) => ({ ...s, effectiveDate: e.target.value }))}
            />
          )}
        </Field>
        <Field label="Ratio anterior" error={fe.oldRatio?.[0]}>
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              value={v.oldRatio}
              onChange={(e) => setV((s) => ({ ...s, oldRatio: e.target.value }))}
              className="num"
            />
          )}
        </Field>
        <Field label="Ratio nuevo" error={fe.newRatio?.[0]}>
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              value={v.newRatio}
              onChange={(e) => setV((s) => ({ ...s, newRatio: e.target.value }))}
              className="num"
            />
          )}
        </Field>
        <Button type="submit" variant="outline" className="col-span-2" disabled={add.isPending}>
          Registrar cambio
        </Button>
      </form>
      {history.length > 0 ? (
        <ul className="mt-4 divide-y divide-border rounded-2xl border">
          {history.map((r) => (
            <li key={r.id} className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm">
              <span>
                <span className="font-semibold">{r.symbol}</span>{" "}
                <span className="num text-muted-foreground">
                  {formatQty(r.oldRatio)} → {formatQty(r.newRatio)} · {formatDate(r.effectiveDate)}
                </span>
              </span>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Eliminar cambio de ratio de ${r.symbol}`}
                onClick={() => del.mutate({ id: r.id })}
              >
                <Trash2 aria-hidden />
              </Button>
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  );
}

function DriftSetting({ value }: { value: string }) {
  const [v, setV] = useState(String(Number(value)));
  const save = useApiMutation(saveInvestmentSettings, {
    successMessage: "Umbral actualizado",
  });
  return (
    <Section
      id="umbral"
      title="Alerta de desvío"
      description="Te avisamos cuando un activo se aleja del objetivo más de estos puntos."
    >
      <form
        className="flex items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ driftThresholdPts: v });
        }}
      >
        <Field label="Umbral (puntos porcentuales)" className="flex-1">
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              value={v}
              onChange={(e) => setV(e.target.value)}
              className="num"
            />
          )}
        </Field>
        <Button type="submit" variant="outline" disabled={save.isPending}>
          Guardar
        </Button>
      </form>
      {save.error ? (
        <Notice tone="danger" className="mt-3">
          {save.error.message}
        </Notice>
      ) : null}
    </Section>
  );
}
