import { useQuery } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Check, Loader2, RefreshCw } from "lucide-react";
import { useState } from "react";
import { Field, NativeSelect, Segmented } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { todayAR } from "@/lib/dates";
import { formatMoney } from "@/lib/format";
import { D } from "@/lib/money";
import { normalizeAmount } from "@/lib/parse";
import { fxForDate, saveOperation } from "../api";
import type { AssetDTO, OperationDTO } from "../types";

type Values = {
  side: "BUY" | "SELL";
  assetId: string;
  date: string;
  quantity: string;
  price: string;
  currency: "ARS" | "USD";
  commission: string;
  fxRate: string;
  broker: string;
  note: string;
};

const num = (s: string) => normalizeAmount(s);
const isNum = (s: string) => /^\d+(\.\d+)?$/.test(num(s));

export function OperationForm({
  assets,
  brokers,
  initial,
  defaultAssetId,
  onDone,
}: {
  assets: Pick<AssetDTO, "id" | "symbol" | "name" | "archived">[];
  brokers: string[];
  initial?: OperationDTO;
  defaultAssetId?: string;
  onDone: () => void;
}) {
  const [v, setV] = useState<Values>(() => ({
    side: initial?.side ?? "BUY",
    assetId: initial?.assetId ?? defaultAssetId ?? assets.find((a) => !a.archived)?.id ?? "",
    date: initial?.date ?? todayAR(),
    quantity: initial?.quantity ?? "",
    price: initial?.price ?? "",
    currency: initial?.currency ?? "ARS",
    commission: initial?.commission && Number(initial.commission) > 0 ? initial.commission : "",
    fxRate: initial?.fxRate ?? "",
    broker: initial?.broker ?? brokers[0] ?? "Balanz",
    note: initial?.note ?? "",
  }));
  const [fxTouched, setFxTouched] = useState(Boolean(initial));
  const set = <K extends keyof Values>(k: K, val: Values[K]) => setV((s) => ({ ...s, [k]: val }));

  // MEP del día de la operación (se precarga si el usuario no lo editó)
  const fx = useQuery({
    queryKey: ["fx", "MEP", v.date],
    queryFn: () => fxForDate(v.date),
    enabled: /^\d{4}-\d{2}-\d{2}$/.test(v.date),
    staleTime: Infinity,
  });
  const fxValue = fxTouched ? v.fxRate : (fx.data?.rate ?? "");

  const save = useApiMutation(saveOperation, {
    successMessage: initial ? "Operación actualizada" : "Operación guardada",
    onSuccess: () => setTimeout(onDone, 450),
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};
  const err = (k: string) => fe[k]?.[0];

  const total =
    isNum(v.quantity) && isNum(v.price)
      ? D(num(v.quantity))
          .times(num(v.price))
          .plus(
            isNum(v.commission)
              ? v.side === "BUY"
                ? num(v.commission)
                : `-${num(v.commission)}`
              : 0,
          )
      : null;
  const fxD = isNum(fxValue) ? D(num(fxValue)) : null;
  const totalOther =
    total && fxD ? (v.currency === "ARS" ? total.div(fxD) : total.times(fxD)) : null;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    save.mutate({
      ...(initial ? { id: initial.id } : {}),
      ...v,
      quantity: num(v.quantity),
      price: num(v.price),
      commission: v.commission ? num(v.commission) : "0",
      fxRate: fxValue ? num(fxValue) : "",
      fxType: "MEP",
    });
  };

  return (
    <form onSubmit={submit} className="grid gap-4" noValidate>
      <Segmented
        name="Tipo de operación"
        value={v.side}
        onChange={(s) => set("side", s)}
        options={[
          { value: "BUY", label: "Compra" },
          { value: "SELL", label: "Venta" },
        ]}
      />

      <div className="grid grid-cols-2 gap-3">
        <Field label="Activo" error={err("assetId")} className="col-span-2 sm:col-span-1">
          {(f) => (
            <NativeSelect {...f} value={v.assetId} onChange={(e) => set("assetId", e.target.value)}>
              {assets
                .filter((a) => !a.archived || a.id === v.assetId)
                .map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.symbol} — {a.name}
                  </option>
                ))}
            </NativeSelect>
          )}
        </Field>
        <Field label="Fecha" error={err("date")} className="col-span-2 sm:col-span-1">
          {(f) => (
            <Input
              {...f}
              type="date"
              max={todayAR()}
              value={v.date}
              onChange={(e) => set("date", e.target.value)}
            />
          )}
        </Field>
        <Field label="Cantidad" error={err("quantity")}>
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              placeholder="10"
              value={v.quantity}
              onChange={(e) => set("quantity", e.target.value)}
              className="num"
            />
          )}
        </Field>
        <Field label="Moneda">
          {() => (
            <Segmented
              name="Moneda"
              value={v.currency}
              onChange={(c) => set("currency", c)}
              options={[
                { value: "ARS", label: "ARS" },
                { value: "USD", label: "USD" },
              ]}
              className="h-11 items-center"
            />
          )}
        </Field>
        <Field label={`Precio unitario (${v.currency})`} error={err("price")}>
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              placeholder={v.currency === "ARS" ? "20620" : "13,38"}
              value={v.price}
              onChange={(e) => set("price", e.target.value)}
              className="num"
            />
          )}
        </Field>
        <Field label={`Comisión (${v.currency})`} error={err("commission")} hint="Total, opcional">
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              placeholder="0"
              value={v.commission}
              onChange={(e) => set("commission", e.target.value)}
              className="num"
            />
          )}
        </Field>
        <Field
          label="Dólar MEP del día"
          error={err("fxRate")}
          hint={
            fx.isFetching
              ? "Buscando cotización…"
              : !fxTouched && fx.data?.date && fx.data.date !== v.date
                ? `Cotización del ${fx.data.date}`
                : "ARS por USD"
          }
          className="col-span-2"
        >
          {(f) => (
            <div className="flex gap-2">
              <Input
                {...f}
                inputMode="decimal"
                placeholder={fx.isFetching ? "…" : "1250"}
                value={fxValue}
                onChange={(e) => {
                  setFxTouched(true);
                  set("fxRate", e.target.value);
                }}
                className="num"
              />
              {fxTouched ? (
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  className="size-11 shrink-0"
                  aria-label="Usar el MEP del día"
                  onClick={() => setFxTouched(false)}
                >
                  <RefreshCw aria-hidden />
                </Button>
              ) : null}
            </div>
          )}
        </Field>
        <Field label="Broker" error={err("broker")}>
          {(f) => (
            <>
              <Input
                {...f}
                list="brokers"
                value={v.broker}
                onChange={(e) => set("broker", e.target.value)}
              />
              <datalist id="brokers">
                {brokers.map((b) => (
                  <option key={b} value={b} />
                ))}
              </datalist>
            </>
          )}
        </Field>
        <Field label="Nota" error={err("note")} className="col-span-2">
          {(f) => (
            <Textarea
              {...f}
              rows={2}
              value={v.note}
              onChange={(e) => set("note", e.target.value)}
              placeholder="Aporte mensual"
            />
          )}
        </Field>
      </div>

      <div
        className="flex items-center justify-between rounded-2xl bg-surface-2 px-4 py-3"
        aria-live="polite"
      >
        <span className="text-sm text-muted-foreground">
          {v.side === "BUY" ? "Total a pagar" : "Total a cobrar"}
        </span>
        <span className="text-right">
          <span className="num block font-bold">
            {total ? formatMoney(total.toNumber(), v.currency) : "—"}
          </span>
          {totalOther ? (
            <span className="num block text-xs text-muted-foreground">
              ≈ {formatMoney(totalOther.toNumber(), v.currency === "ARS" ? "USD" : "ARS")}
            </span>
          ) : null}
        </span>
      </div>

      <Button
        type="submit"
        size="lg"
        disabled={save.isPending || save.isSuccess}
        className="w-full"
      >
        {save.isPending ? <Loader2 aria-hidden className="animate-spin" /> : null}
        {save.isSuccess ? (
          <motion.span
            initial={{ scale: 0.6, opacity: 0 }}
            animate={{ scale: 1, opacity: 1 }}
            className="inline-flex items-center gap-2"
          >
            <Check aria-hidden /> Guardado
          </motion.span>
        ) : save.isPending ? (
          "Guardando…"
        ) : initial ? (
          "Guardar cambios"
        ) : (
          "Guardar operación"
        )}
      </Button>
    </form>
  );
}
