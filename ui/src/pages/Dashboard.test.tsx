import { afterEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import Dashboard from "@/pages/Dashboard";
import { callTakerAuth, json, renderWithClient, stubApi } from "@/test/render";

const smsc = (name: string, status: string, enabled = true) => ({
  name,
  enabled,
  addresses: ["10.0.0.1:2775"],
  texts: { system_id: name, password: "" },
  aml: null,
  tls: {},
  sessions: enabled
    ? [
        {
          account: "texts",
          address: "10.0.0.1:2775",
          status,
          since: "",
          smsc_system_id: "",
          last_error: "",
          last_error_at: null,
          next_attempt: null,
        },
      ]
    : [],
  created_at: "",
});

const metrics = `# HELP x
process_resident_memory_bytes 52428800
ellapsap_database_storage_bytes{file="main"} 4096
ellapsap_database_storage_bytes{file="wal"} 4096
process_start_time_seconds 1764590400
`;

describe("Dashboard", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows the SMSCs and the system", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": () =>
          json(200, {
            result: {
              items: [
                smsc("a", "bound"),
                smsc("b", "disconnected"),
                smsc("off", "bound", false),
              ],
            },
          }),
        "/api/v1/metrics": () => new Response(metrics, { status: 200 }),
        "/api/v1/texts/counts": () =>
          json(200, { result: { since: "", received: 4, sent: 2 } }),
        "/api/v1/calls/counts": () =>
          json(200, {
            result: { since: "", received: 5, ringing: 2, abandoned: 1 },
          }),
      }),
    );

    renderWithClient(<Dashboard />, "/");

    expect(await screen.findByText("1/2")).toBeInTheDocument();
    expect(screen.getByText("Bound")).toBeInTheDocument();
    expect(await screen.findByText("50 MiB")).toBeInTheDocument();
    expect(
      await screen.findByText("Received in 24 h · 2 sent"),
    ).toBeInTheDocument();
    expect(screen.getByText("8 KiB")).toBeInTheDocument();
    expect(
      screen.getByText("Ringing · 5 in 24 h, 1 abandoned"),
    ).toBeInTheDocument();
    const titles = screen
      .getAllByText(/^(Calls|Texts|SMSCs)$/)
      .map((e) => e.textContent);
    expect(titles).toEqual(["Calls", "Texts", "SMSCs"]);
    expect(
      screen.getByRole("heading", { name: "Overview" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "System" })).toBeInTheDocument();
  });

  it("says when no SMSC is enabled", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": () => json(200, { result: { items: [] } }),
        "/api/v1/metrics": () => new Response("", { status: 200 }),
      }),
    );

    renderWithClient(<Dashboard />, "/");

    expect(await screen.findByText("None")).toBeInTheDocument();
    expect(await screen.findAllByText("N/A")).toHaveLength(3);
  });

  it("shows a call taker only the calls and texts", async () => {
    const fetch = vi.fn(
      stubApi({
        "/api/v1/texts/counts": () =>
          json(200, { result: { since: "", received: 4, sent: 2 } }),
        "/api/v1/calls/counts": () =>
          json(200, {
            result: { since: "", received: 0, ringing: 0, abandoned: 0 },
          }),
      }),
    );
    vi.stubGlobal("fetch", fetch);

    renderWithClient(<Dashboard />, "/", callTakerAuth);

    expect(
      await screen.findByText("Received in 24 h · 2 sent"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "System" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("SMSCs")).not.toBeInTheDocument();
    expect(
      await screen.findByText("Ringing · 0 in 24 h, 0 abandoned"),
    ).toBeInTheDocument();
    expect(fetch).toHaveBeenCalledTimes(2);
  });
});
