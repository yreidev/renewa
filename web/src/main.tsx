import "./styles/index.css";

import { Toast } from "@heroui/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { PrivacyProvider } from "./contexts/privacy-context";
import { ThemeProvider } from "./contexts/theme-context";
import { router } from "./router";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

const rootEl = document.getElementById("root");
if (!rootEl) {
  throw new Error("Root mount element #root not found");
}

createRoot(rootEl).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <PrivacyProvider>
          <Toast.Provider placement="bottom end" />
          <RouterProvider router={router} />
        </PrivacyProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>,
);
