import { afterEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import { QueueProvider } from "@/contexts/QueueContext";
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

const callCounts = (counts: Partial<Record<string, number>> = {}) => ({
  result: {
    start: "",
    end: "",
    received: 0,
    ringing: 0,
    in_progress: 0,
    answered: 0,
    answered_within_15s: 0,
    answered_within_20s: 0,
    abandoned: 0,
    ...counts,
  },
});

const card = (title: string) =>
  screen
    .getAllByText(title)
    .find((e) => e.closest(".MuiCardHeader-root"))
    ?.closest(".MuiPaper-root") as HTMLElement;

describe("Dashboard", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows the activity, the connections and the system", async () => {
    const counts = vi.fn((_url: URL) =>
      json(
        200,
        callCounts({
          received: 10,
          ringing: 2,
          in_progress: 1,
          answered: 8,
          answered_within_15s: 6,
          answered_within_20s: 7,
          abandoned: 2,
        }),
      ),
    );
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
        "/api/v1/sip-trunks": () =>
          json(200, { result: { items: [{ name: "ella-ims" }] } }),
        "/api/v1/metrics": () => new Response(metrics, { status: 200 }),
        "/api/v1/incidents/counts": () =>
          json(200, { result: { open: 3, active: 1 } }),
        "/api/v1/calls/counts": counts,
        "/api/v1/queue": (url) =>
          url.searchParams.has("version")
            ? (new Promise(() => {}) as unknown as Response)
            : json(200, {
                result: {
                  version: 1,
                  now: new Date().toISOString(),
                  warning_after_seconds: 15,
                  available: 0,
                  items: [
                    {
                      kind: "call",
                      incident_id: "urn:emergency:uid:incidentid:x:y",
                      call_id: 1,
                      text_id: null,
                      number: "+15555550100",
                      service: "urn:service:sos",
                      text: "",
                      located: true,
                      waiting_since: new Date().toISOString(),
                    },
                  ],
                  abandoned: [
                    {
                      kind: "abandoned",
                      incident_id: "urn:emergency:uid:incidentid:z:y",
                      call_id: 2,
                      text_id: null,
                      number: "+15555550101",
                      service: "urn:service:sos",
                      text: "",
                      located: false,
                      waiting_since: new Date().toISOString(),
                    },
                  ],
                },
              }),
      }),
    );

    renderWithClient(
      <QueueProvider>
        <Dashboard />
      </QueueProvider>,
      "/",
    );

    expect(
      await screen.findByText("1 with a call in progress"),
    ).toBeInTheDocument();
    expect(within(card("Waiting")).getByText("1")).toBeInTheDocument();
    expect(
      within(card("Waiting")).getByText(/1 abandoned, not called back/),
    ).toBeInTheDocument();
    expect(within(card("Call Takers")).getByText("0")).toBeInTheDocument();
    expect(
      within(card("Call Takers")).getByText("Nobody hears an emergency"),
    ).toBeInTheDocument();
    expect(within(card("In Progress")).getByText("1")).toBeInTheDocument();

    const outcomes = await screen.findByRole("table", {
      name: "Emergency calls in the last 24 hours",
    });
    const row = (label: string) =>
      within(outcomes).getByText(label).closest("tr") as HTMLElement;
    expect(within(row("Answered")).getByText("8")).toBeInTheDocument();
    expect(within(row("Answered")).getByText("80%")).toBeInTheDocument();
    expect(within(row("Abandoned")).getByText("20%")).toBeInTheDocument();
    expect(within(row("Ringing")).getByText("2")).toBeInTheDocument();
    expect(
      within(outcomes).queryByText("Not Answered"),
    ).not.toBeInTheDocument();
    expect(within(row("Total")).getByText("10")).toBeInTheDocument();

    const answer = card("Answer Time, Last 24 Hours");
    expect(within(answer).getByText("75%")).toBeInTheDocument();
    expect(within(answer).getByText("88%")).toBeInTheDocument();
    expect(counts.mock.calls.at(-1)?.[0]?.search).toBe("");
    expect(
      screen.queryByRole("button", { name: /Time range/ }),
    ).not.toBeInTheDocument();

    const connections = (await screen.findByText("SIP Trunks")).closest(
      "a",
    ) as HTMLElement;
    expect(connections).toHaveAttribute("href", "/connections");
    expect(within(connections).getByText("1")).toBeInTheDocument();
    expect(within(connections).getByText("3")).toBeInTheDocument();
    expect(within(connections).getByText("3")).toHaveStyle({
      color: "rgb(237, 108, 2)",
    });
    expect(await screen.findByText("50 MiB")).toBeInTheDocument();
    expect(screen.getByText("8 KiB")).toBeInTheDocument();

    const titles = screen
      .getAllByText(
        /^(Open Incidents|Waiting|In Progress|Call Takers|Last 24 Hours|Answer Time, Last 24 Hours|Connections|Process Memory)$/,
      )
      .filter((e) => e.closest(".MuiCardHeader-root"))
      .map((e) => e.textContent);
    expect(titles).toEqual([
      "Open Incidents",
      "Waiting",
      "In Progress",
      "Call Takers",
      "Last 24 Hours",
      "Answer Time, Last 24 Hours",
      "Connections",
      "Process Memory",
    ]);
  });

  it("shows no ratio without calls", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": () => json(200, { result: { items: [] } }),
        "/api/v1/sip-trunks": () => json(200, { result: { items: [] } }),
        "/api/v1/metrics": () => new Response("", { status: 200 }),
        "/api/v1/incidents/counts": () =>
          json(200, { result: { open: 0, active: 0 } }),
        "/api/v1/calls/counts": () => json(200, callCounts()),
      }),
    );

    renderWithClient(<Dashboard />, "/");

    expect(await screen.findAllByText("—")).toHaveLength(2);
    expect(await screen.findAllByText("N/A")).toHaveLength(3);
  });

  it("shows a call taker only the activity", async () => {
    const fetch = vi.fn(
      stubApi({
        "/api/v1/incidents/counts": () =>
          json(200, { result: { open: 3, active: 1 } }),
        "/api/v1/calls/counts": () => json(200, callCounts()),
      }),
    );
    vi.stubGlobal("fetch", fetch);

    renderWithClient(<Dashboard />, "/", callTakerAuth);

    expect(
      await screen.findByText("1 with a call in progress"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "System" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Connections")).not.toBeInTheDocument();
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
  });
});
