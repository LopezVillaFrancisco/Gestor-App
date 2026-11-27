import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { ChatMessage, ChatReply } from "./instructions";

/** Contexto financiero que la API le pasa al modelo (se muestra para que sea transparente). */
export type AssistantContext = {
  text: string;
  symbols: string[];
  generatedAt: string;
  /** false si la API no tiene GEMINI_API_KEY. */
  enabled: boolean;
};

export const assistantContextQuery = queryOptions({
  queryKey: ["assistant-context"],
  queryFn: ({ signal }) => api.get<AssistantContext>("/v1/assistant/context", undefined, signal),
  staleTime: 5 * 60_000,
});

export const postChat = (input: { question: string; history: ChatMessage[] }) =>
  api.post<ChatReply>("/v1/assistant/chat", input);
