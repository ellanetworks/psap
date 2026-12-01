import { afterEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import Dashboard from "@/pages/Dashboard";
import { json, renderWithClient, stubApi } from "@/test/render";

describe("Dashboard", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows the version and readiness", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/status": () =>
          json(200, { result: { version: "v0.0.1", revision: "" } }),
        "/api/v1/readyz": () =>
          json(200, {
            result: {
              ready: true,
              checks: [{ name: "database", ok: true, detail: "" }],
            },
          }),
      }),
    );

    renderWithClient(<Dashboard />);

    expect(await screen.findByText("v0.0.1")).toBeInTheDocument();
    expect(screen.getByText("development")).toBeInTheDocument();
    expect(await screen.findByText("Ready")).toBeInTheDocument();
  });

  it("shows when it is not ready", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/status": () =>
          json(200, { result: { version: "v0.0.1", revision: "abc" } }),
        "/api/v1/readyz": () =>
          json(503, {
            result: {
              ready: false,
              checks: [{ name: "database", ok: false, detail: "down" }],
            },
          }),
      }),
    );

    renderWithClient(<Dashboard />);

    expect(await screen.findByText("Not ready")).toBeInTheDocument();
  });
});
