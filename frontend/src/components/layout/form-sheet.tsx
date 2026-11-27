import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { useIsDesktop } from "@/hooks/use-media-query";
import { cn } from "@/lib/utils";

/** Panel de formulario: hoja inferior en el celular, lateral en desktop. */
export function FormSheet({
  open,
  onOpenChange,
  title,
  description,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  children: React.ReactNode;
}) {
  const desktop = useIsDesktop();
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side={desktop ? "right" : "bottom"}
        className={cn(
          "gap-0 bg-card p-0",
          desktop ? "w-[460px] sm:max-w-[460px]" : "max-h-[92dvh] rounded-t-[28px]",
        )}
      >
        {!desktop ? (
          <div
            aria-hidden
            className="mx-auto mt-2.5 h-1.5 w-10 rounded-full bg-muted-foreground/30"
          />
        ) : null}
        <SheetHeader className="px-5 pt-4 pb-2 sm:px-6 sm:pt-6">
          <SheetTitle className="text-lg font-bold">{title}</SheetTitle>
          {description ? <SheetDescription>{description}</SheetDescription> : null}
        </SheetHeader>
        <div className="safe-bottom overflow-y-auto px-5 pb-6 sm:px-6">{children}</div>
      </SheetContent>
    </Sheet>
  );
}
