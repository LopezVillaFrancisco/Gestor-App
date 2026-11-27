import { Plus } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { FormSheet } from "@/components/layout/form-sheet";
import { Button } from "@/components/ui/button";
import type { AssetDTO } from "../types";
import { OperationForm } from "./operation-form";

export function NewOperationButton({
  assets,
  brokers,
  defaultAssetId,
  label = "Nueva operación",
  variant = "default",
}: {
  assets: AssetDTO[];
  brokers: string[];
  defaultAssetId?: string;
  label?: string;
  variant?: "default" | "outline";
}) {
  const [open, setOpen] = useState(false);
  if (assets.filter((a) => !a.archived).length === 0) {
    return (
      <Button asChild variant={variant}>
        <Link to="/inversiones/activos">
          <Plus aria-hidden /> Agregar activo
        </Link>
      </Button>
    );
  }
  return (
    <>
      <Button variant={variant} onClick={() => setOpen(true)}>
        <Plus aria-hidden /> <span className="hidden sm:inline">{label}</span>
        <span className="sm:hidden">Operación</span>
      </Button>
      <FormSheet
        open={open}
        onOpenChange={setOpen}
        title="Nueva operación"
        description="Compra o venta en tu broker."
      >
        {open ? (
          <OperationForm
            assets={assets}
            brokers={brokers}
            defaultAssetId={defaultAssetId}
            onDone={() => setOpen(false)}
          />
        ) : null}
      </FormSheet>
    </>
  );
}
