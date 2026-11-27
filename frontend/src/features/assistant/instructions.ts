// Textos del asistente del lado del cliente. Las instrucciones de sistema viven en la API
// (backend/internal/assistant/text.go): el navegador nunca decide qué se le pide al modelo.

export const QUICK_ACTIONS = [
  {
    id: "portfolio",
    label: "¿Cómo está mi cartera hoy?",
    prompt:
      "¿Cómo está mi cartera hoy? Resumí el valor, el resultado, cómo viene contra la distribución objetivo y qué me conviene mirar.",
  },
  {
    id: "contribution",
    label: "¿A qué destino el aporte de este mes?",
    prompt:
      "¿A qué destino el aporte de este mes? Tené en cuenta mi reparto del presupuesto, el colchón y la sugerencia matemática de rebalanceo del contexto, y marcá los riesgos.",
  },
  {
    id: "diversify",
    label: "Sugerime opciones para diversificar",
    prompt:
      "Sugerime opciones para diversificar mi cartera (CEDEARs, ETFs, renta fija u otras), acordes a mi perfil y horizonte. Buscá información actual y citá fuentes.",
  },
] as const;

export const assetPrompt = (symbol: string) =>
  `¿Qué se dice de ${symbol}? Buscá noticias y análisis recientes, citá las fuentes y decime cómo impacta en mi cartera.`;

/** Mismos topes que valida la API (assistant.MaxHistory y assistant.MaxQuestionChars). */
export const MAX_HISTORY = 10;
export const MAX_QUESTION_CHARS = 2000;

export type ChatMessage = { role: "user" | "model"; text: string };
export type ChatSource = { title: string; url: string };
export type ChatReply = { text: string; sources: ChatSource[]; model: string };
