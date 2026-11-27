import "@fontsource-variable/manrope";
import "./styles.css";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { Providers } from "@/components/providers";
import { queryClient } from "@/lib/query-client";
import { supabase } from "@/lib/supabase";
import { router } from "./router";

// Al cerrar sesión (botón, token revocado o un 401 de la API) se vacía la caché, para que otra
// sesión nunca vea datos de la anterior, y se vuelve al login.
supabase.auth.onAuthStateChange((event) => {
  if (event !== "SIGNED_OUT") return;
  queryClient.clear();
  void router.navigate({ to: "/login", replace: true });
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Providers>
      <RouterProvider router={router} />
    </Providers>
  </StrictMode>,
);
