import type { ReactElement } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { AuthContext, authFor, type Auth } from "@/contexts/AuthContext";
import { SnackbarProvider } from "@/contexts/SnackbarContext";
import { VoiceProvider } from "@/contexts/VoiceContext";
import { RoleID } from "@/queries/users";

export const adminAuth = authFor("admin@example.com", RoleID.Admin);
export const callTakerAuth = authFor("taker@example.com", RoleID.CallTaker);

export const renderWithClient = (
  ui: ReactElement,
  path?: string,
  auth: Auth = adminAuth,
) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const routed =
    path === undefined ? (
      ui
    ) : (
      <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
    );

  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <SnackbarProvider>
          <AuthContext.Provider value={auth}>
            <VoiceProvider>{routed}</VoiceProvider>
          </AuthContext.Provider>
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
