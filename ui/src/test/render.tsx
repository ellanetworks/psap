import type { ReactElement } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { SnackbarProvider } from "@/contexts/SnackbarContext";

export const renderWithClient = (ui: ReactElement, path = "/") => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });

  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <SnackbarProvider>
          <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
        </SnackbarProvider>
      </QueryClientProvider>,
    ),
  };
};

export const stubApi = (
  routes: Record<string, (url: URL, init?: RequestInit) => Response>,
) => {
  return async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://psap.test");
    const route = routes[url.pathname];
    if (!route) {
      return new Response(JSON.stringify({ error: "not found" }), {
        status: 404,
      });
    }
    return route(url, init);
  };
};

export const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status });
