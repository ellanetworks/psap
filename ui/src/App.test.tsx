import { afterEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import App from "@/App";
import { json, renderWithClient, stubApi } from "@/test/render";

describe("App", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("opens the dashboard and shows the version", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/status": () =>
          json(200, { result: { version: "v0.0.1", revision: "" } }),
        "/api/v1/smscs": () => json(200, { result: { items: [] } }),
        "/api/v1/metrics": () => new Response("", { status: 200 }),
      }),
    );

    renderWithClient(<App />, "/");

    expect(
      await screen.findByRole("heading", { name: "Dashboard" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("v0.0.1")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "SMSCs" })).toHaveAttribute(
      "href",
      "/smscs",
    );
    expect(screen.getByText("Connections")).toBeInTheDocument();
  });
});
