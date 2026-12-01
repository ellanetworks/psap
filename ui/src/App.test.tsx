import { afterEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import App from "@/App";
import { json, renderWithClient, stubApi } from "@/test/render";

describe("App", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("opens the dashboard from the root", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/status": () =>
          json(200, { result: { version: "v0.0.1", revision: "" } }),
        "/api/v1/readyz": () =>
          json(200, { result: { ready: true, checks: [] } }),
      }),
    );

    renderWithClient(<App />, "/");

    expect(
      await screen.findByRole("heading", { name: "Dashboard" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Settings" })).toHaveAttribute(
      "href",
      "/settings",
    );
  });
});
