import { afterEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import App from "@/App";
import { RoleID } from "@/queries/users";
import { makeToken } from "@/test/jwt";
import { json, renderWithClient, stubApi } from "@/test/render";

const serve = (role: RoleID | null) =>
  vi.stubGlobal(
    "fetch",
    stubApi({
      "/api/v1/auth/refresh": () =>
        role === null
          ? json(401, { error: "No valid session" })
          : json(200, {
              result: { token: makeToken("user@example.com", role) },
            }),
      "/api/v1/status": () =>
        json(200, {
          result: { version: "v0.0.1", revision: "", initialized: true },
        }),
      "/api/v1/smscs": () => json(200, { result: { items: [] } }),
      "/api/v1/texts/counts": () =>
        json(200, { result: { since: "", received: 0, sent: 0 } }),
      "/api/v1/metrics": () => new Response("", { status: 200 }),
    }),
  );

afterEach(() => {
  vi.unstubAllGlobals();
  sessionStorage.clear();
});

describe("App", () => {
  it("opens the dashboard of an admin, with every section", async () => {
    serve(RoleID.Admin);

    renderWithClient(<App />, "/");

    expect(
      await screen.findByRole("heading", { name: "Dashboard" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("v0.0.1")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Connections" })).toHaveAttribute(
      "href",
      "/connections",
    );
    expect(
      screen.queryByRole("link", { name: "SMSCs" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Users" })).toBeInTheDocument();
  });

  it("shows a call taker only the dashboard and the incidents", async () => {
    serve(RoleID.CallTaker);

    renderWithClient(<App />, "/smscs");

    expect(
      await screen.findByRole("heading", { name: "Dashboard" }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: "Incidents" }).length,
    ).toBeGreaterThan(0);
    expect(
      screen.queryByRole("link", { name: "SMSCs" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Users" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("SMSCs")).not.toBeInTheDocument();
  });

  it("sends a visitor without a session to the login page", async () => {
    serve(null);

    renderWithClient(<App />, "/incidents");

    expect(
      await screen.findByRole("heading", { name: "Login" }),
    ).toBeInTheDocument();
  });
});
