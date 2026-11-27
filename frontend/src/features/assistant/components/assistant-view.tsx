import { useMutation, useSuspenseQuery } from "@tanstack/react-query";
import {
  ExternalLink,
  LineChart,
  Loader2,
  Newspaper,
  PiggyBank,
  RefreshCw,
  SendHorizontal,
  Shapes,
  ShieldCheck,
  Sparkles,
  Trash2,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { toast } from "sonner";
import { Notice } from "@/components/feedback/states";
import { PageHeader, Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { formatNumber, formatRelative } from "@/lib/format";
import { cn } from "@/lib/utils";
import { assistantContextQuery, postChat } from "../api";
import {
  assetPrompt,
  MAX_HISTORY,
  MAX_QUESTION_CHARS,
  QUICK_ACTIONS,
  type ChatMessage,
  type ChatSource,
} from "../instructions";

const ICONS = { portfolio: LineChart, contribution: PiggyBank, diversify: Shapes } as const;

type Turn = ChatMessage & { id: number; sources?: ChatSource[] };

export function AssistantView() {
  // La ruta ya precargó el contexto en el loader: acá nunca arranca vacío.
  const ctx = useSuspenseQuery(assistantContextQuery);
  const enabled = ctx.data.enabled;
  const [turns, setTurns] = useState<Turn[]>([]);
  const [question, setQuestion] = useState("");
  const nextId = useRef(0);
  const bottom = useRef<HTMLDivElement>(null);

  const chat = useMutation({
    mutationFn: postChat,
    onSuccess: (r) =>
      setTurns((t) => [
        ...t,
        { id: nextId.current++, role: "model", text: r.text, sources: r.sources },
      ]),
    onError: (e, vars) => {
      toast.error(e.message || "Algo salió mal.");
      // Saca la pregunta fallida y la devuelve al campo para reintentar
      setTurns((t) => t.slice(0, -1));
      setQuestion(vars.question);
    },
  });

  useEffect(() => {
    bottom.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [turns.length, chat.isPending]);

  const ask = (q: string) => {
    const text = q.trim();
    if (!text || chat.isPending || !enabled) return;
    const history = turns.slice(-MAX_HISTORY).map(({ role, text }) => ({ role, text }));
    setTurns((t) => [...t, { id: nextId.current++, role: "user", text }]);
    setQuestion("");
    chat.mutate({ question: text, history });
  };

  return (
    <>
      <PageHeader
        title="Asistente"
        description="Preguntale a Gemini sobre tus finanzas, con tu contexto incluido."
      />

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          {!enabled ? (
            <Notice tone="warning">
              El asistente no está configurado. Creá una clave en Google AI Studio y cargala como{" "}
              <code className="font-mono">GEMINI_API_KEY</code> en las variables de entorno.
            </Notice>
          ) : null}

          {/* Conversación */}
          <Section
            id="chat"
            title="Conversación"
            action={
              turns.length ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setTurns([])}
                  disabled={chat.isPending}
                >
                  <Trash2 aria-hidden /> Nueva
                </Button>
              ) : null
            }
          >
            {turns.length === 0 && !chat.isPending ? (
              <div className="grid place-items-center gap-2 rounded-2xl bg-surface-2 px-4 py-8 text-center">
                <Sparkles aria-hidden className="size-6 text-primary" />
                <p className="text-sm text-muted-foreground">
                  Elegí un acceso rápido o escribí tu pregunta. Gemini recibe tu cartera,
                  presupuesto, colchón y noticias recientes de tus activos.
                </p>
              </div>
            ) : (
              <div className="grid gap-3" aria-live="polite">
                {turns.map((t) =>
                  t.role === "user" ? (
                    <div
                      key={t.id}
                      className="ml-auto max-w-[85%] rounded-2xl bg-primary px-4 py-2.5 text-sm whitespace-pre-wrap text-primary-foreground"
                    >
                      {t.text}
                    </div>
                  ) : (
                    <div key={t.id} className="min-w-0 rounded-2xl border bg-card px-4 py-3">
                      <div className="prose-chat text-sm leading-relaxed">
                        <ReactMarkdown
                          remarkPlugins={[remarkGfm]}
                          components={{
                            a: (props) => (
                              <a
                                {...props}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="font-semibold text-primary underline underline-offset-2"
                              />
                            ),
                          }}
                        >
                          {t.text}
                        </ReactMarkdown>
                      </div>
                      {t.sources?.length ? (
                        <div className="mt-3 border-t pt-2.5">
                          <p className="mb-1.5 text-label text-muted-foreground">Fuentes</p>
                          <ul className="grid gap-1">
                            {t.sources.map((s) => (
                              <li key={s.url} className="min-w-0">
                                <a
                                  href={s.url}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  className="inline-flex max-w-full items-center gap-1.5 text-xs text-primary hover:underline"
                                >
                                  <ExternalLink aria-hidden className="size-3 shrink-0" />
                                  <span className="truncate">{s.title}</span>
                                </a>
                              </li>
                            ))}
                          </ul>
                        </div>
                      ) : null}
                    </div>
                  ),
                )}
                {chat.isPending ? (
                  <div className="flex items-center gap-2 rounded-2xl border bg-card px-4 py-3 text-sm text-muted-foreground">
                    <Loader2 aria-hidden className="size-4 animate-spin" /> Gemini está analizando…
                  </div>
                ) : null}
              </div>
            )}
            <div ref={bottom} />

            <form
              className="mt-4 grid gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                ask(question);
              }}
            >
              <label htmlFor="q" className="sr-only">
                Escribí tu pregunta
              </label>
              <Textarea
                id="q"
                rows={3}
                maxLength={MAX_QUESTION_CHARS}
                value={question}
                onChange={(e) => setQuestion(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    ask(question);
                  }
                }}
                placeholder="¿Me conviene sumar algo de renta fija en dólares?"
                disabled={!enabled}
              />
              <Button
                type="submit"
                size="lg"
                disabled={!enabled || !question.trim() || chat.isPending}
              >
                {chat.isPending ? (
                  <Loader2 aria-hidden className="animate-spin" />
                ) : (
                  <SendHorizontal aria-hidden />
                )}{" "}
                Preguntar
              </Button>
            </form>
          </Section>
        </div>

        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          {/* Accesos rápidos */}
          <Section id="rapidos" title="Accesos rápidos">
            <div className="grid gap-2.5">
              {QUICK_ACTIONS.map((a) => {
                const Icon = ICONS[a.id];
                return (
                  <button
                    key={a.id}
                    type="button"
                    onClick={() => ask(a.prompt)}
                    disabled={!enabled || chat.isPending}
                    className="group flex items-center gap-3 rounded-2xl border bg-card px-4 py-3.5 text-left transition-all hover:border-primary/50 hover:bg-accent/40 active:scale-[0.99] disabled:pointer-events-none disabled:opacity-50"
                  >
                    <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent text-accent-foreground">
                      <Icon aria-hidden className="size-5" />
                    </span>
                    <span className="flex-1 font-semibold">{a.label}</span>
                  </button>
                );
              })}
            </div>

            {ctx.data.symbols.length ? (
              <div className="mt-5">
                <p className="mb-2 flex items-center gap-1.5 text-label text-muted-foreground">
                  <Newspaper aria-hidden className="size-3.5" /> ¿Qué se dice de…?
                </p>
                <div className="flex flex-wrap gap-2">
                  {ctx.data.symbols.map((s) => (
                    <button
                      key={s}
                      type="button"
                      onClick={() => ask(assetPrompt(s))}
                      disabled={!enabled || chat.isPending}
                      className="inline-flex h-9 items-center gap-1.5 rounded-full border bg-card px-3.5 text-sm font-semibold transition-colors hover:border-primary hover:text-primary disabled:pointer-events-none disabled:opacity-50"
                    >
                      {s}
                    </button>
                  ))}
                </div>
              </div>
            ) : null}
          </Section>

          {/* Contexto */}
          <Section
            id="contexto"
            title="Tu contexto"
            description={`Actualizado ${formatRelative(ctx.data.generatedAt)} · ${formatNumber(ctx.data.text.length, 0)} caracteres`}
            action={
              <Button
                variant="ghost"
                size="sm"
                onClick={() => ctx.refetch()}
                disabled={ctx.isFetching}
              >
                <RefreshCw aria-hidden className={cn(ctx.isFetching && "animate-spin")} />{" "}
                Actualizar
              </Button>
            }
          >
            {ctx.isError ? (
              <Notice tone="danger" className="mb-3">
                No pudimos actualizar el contexto.
              </Notice>
            ) : null}
            <details className="group">
              <summary className="cursor-pointer text-sm font-semibold text-primary">
                Ver qué recibe Gemini
              </summary>
              <pre className="mt-3 max-h-80 overflow-auto rounded-2xl bg-surface-2 p-3.5 font-sans text-xs leading-relaxed whitespace-pre-wrap text-muted-foreground">
                {ctx.data.text}
              </pre>
            </details>
            <p className="mt-4 flex items-start gap-2 text-xs text-muted-foreground">
              <ShieldCheck aria-hidden className="mt-0.5 size-4 shrink-0 text-gain" />
              Cada pregunta envía este contexto a la API de Gemini (Google) desde el servidor. La
              clave nunca llega al navegador.
            </p>
          </Section>
        </div>
      </div>
    </>
  );
}
