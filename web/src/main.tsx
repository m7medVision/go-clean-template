import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import ReactDOM from "react-dom/client";

import { initAnalytics } from "#/lib/analytics";
import { initErrorTracking } from "#/lib/error-tracking";
import { initTheme } from "#/lib/theme";
import { queryClient, router } from "./router";

initTheme();
void initErrorTracking();
void initAnalytics();

const rootElement = document.getElementById("app");

if (rootElement && !rootElement.innerHTML) {
  ReactDOM.createRoot(rootElement).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </StrictMode>,
  );
}
