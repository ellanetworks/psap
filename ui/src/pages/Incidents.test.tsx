import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import Incidents from "@/pages/Incidents";
import { incidentPath, type Incident } from "@/queries/incidents";
import { incident, incidentURN } from "@/test/fixtures";
import { callTakerAuth, json, renderWithClient, stubApi } from "@/test/render";

vi.mock("@/components/IncidentsMap", () => ({
  default: ({
    incidents,
    active,
    onOpen,
  }: {
    incidents: Incident[];
    active: string | null;
    onOpen: (id: string) => void;
  }) => (
    <section aria-label="Map of the incidents" data-active={active ?? ""}>
      {incidents.map((i) => (
        <button key={i.id} type="button" onClick={() => onOpen(i.id)}>
          Pin {i.id}
        </button>
      ))}
    </section>
  ),
}));

afterEach(() => vi.unstubAllGlobals());

describe("Incidents", () => {
  it("lists the open incidents", async () => {
    const list = vi.fn((url: URL) =>
      json(200, {
        result: {
          items:
            url.searchParams.get("state") === "open"
              ? [
                  incident,
                  {
                    ...incident,
                    id: incidentURN("01KBN3W2D0RINGINGRINGINGRI"),
                    ringing: true,
                    last_call: "ringing",
                    live: true,
                    numbers: [],
                    calls: 1,
                    texts: 0,
                  },
                ]
              : [],
        },
      }),
    );
    vi.stubGlobal("fetch", stubApi({ "/api/v1/incidents": list }));

    renderWithClient(<Incidents />, "/", callTakerAuth);

    const link = await screen.findByRole("link", { name: "JKMNPQRS" });
    expect(link).toHaveAttribute("href", incidentPath(incident.id));
    expect(link).toHaveAttribute("title", incident.id);
    const row = link.closest("[role=row]") as HTMLElement;
    expect(within(row).getByText("+15555550100")).toBeInTheDocument();
    expect(within(row).getByText("Open")).toBeInTheDocument();
    expect(within(row).getByText("2 calls, 1 text")).toBeInTheDocument();

    const ringing = screen
      .getByRole("link", { name: "INGINGRI" })
      .closest("[role=row]") as HTMLElement;
    expect(within(ringing).getByText("Ringing")).toBeInTheDocument();
    expect(within(ringing).getByText("Unknown")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Edit retention" }),
    ).not.toBeInTheDocument();
  });

  it("shows the type and where each emergency is, else where the caller is", async () => {
    const located = {
      ...incident,
      type: "CARDIAC",
      type_label: "Cardiac Problems",
      location: {
        shape: null,
        civic: [
          { name: "HNO", value: "12" },
          { name: "RD", value: "Main St" },
        ],
        method: "Manual",
        verified: true,
        source: { kind: "manual" as const },
        set_by: "taker@example.com",
        set_at: "2026-12-01T10:03:00Z",
      },
    };
    const caller = {
      ...incident,
      id: incidentURN("01KBN3W2D0CALLERCALLERCALL"),
      caller_location: {
        source: "aml" as const,
        id: 1,
        at: "2026-12-01T10:01:00Z",
        location: {
          shape: {
            type: "Circle" as const,
            positions: [{ latitude: 45.4, longitude: -75.7 }],
            radius: 8,
          },
          method: "GNSS",
        },
      },
    };
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/incidents": () =>
          json(200, { result: { items: [located, caller] } }),
      }),
    );

    renderWithClient(<Incidents />, "/", callTakerAuth);

    const row = (id: string) =>
      screen
        .getByRole("link", { name: id })
        .closest("[role=row]") as HTMLElement;
    await screen.findByRole("link", { name: "LLERCALL" });
    expect(within(row("JKMNPQRS")).getByText("12 Main St")).toBeInTheDocument();
    expect(
      within(row("JKMNPQRS")).getByText("Cardiac Problems"),
    ).toBeInTheDocument();
    expect(
      within(row("LLERCALL")).getByText("45.40000, -75.70000 ±8 m"),
    ).toBeInTheDocument();
  });

  it("searches every incident by number", async () => {
    const list = vi.fn((_url: URL) => json(200, { result: { items: [] } }));
    vi.stubGlobal("fetch", stubApi({ "/api/v1/incidents": list }));

    renderWithClient(<Incidents />, "/", callTakerAuth);

    expect(await screen.findByText("No open incident.")).toBeInTheDocument();

    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Status" }));
    fireEvent.click(await screen.findByRole("option", { name: "All" }));
    fireEvent.change(screen.getByRole("searchbox", { name: "Search" }), {
      target: { value: "5550100" },
    });

    await waitFor(() => {
      const url = list.mock.calls.at(-1)?.[0];
      expect(url?.searchParams.get("q")).toBe("5550100");
      expect(url?.searchParams.has("state")).toBe(false);
    });
    expect(await screen.findByText("No incident matches.")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Clear search" }));
    expect(screen.getByRole("searchbox", { name: "Search" })).toHaveValue("");
    expect(await screen.findByText("No incidents.")).toBeInTheDocument();
  });

  it("filters on the statuses the table shows", async () => {
    const list = vi.fn((_url: URL) =>
      json(200, {
        result: {
          items: [
            { ...incident, ringing: true, last_call: "ringing", live: true },
          ],
        },
      }),
    );
    vi.stubGlobal("fetch", stubApi({ "/api/v1/incidents": list }));

    renderWithClient(<Incidents />, "/", callTakerAuth);

    const row = (await screen.findByRole("link", { name: "JKMNPQRS" })).closest(
      "[role=row]",
    ) as HTMLElement;
    expect(within(row).getByText("Ringing")).toBeInTheDocument();
    expect(within(row).getByText("Open")).toBeInTheDocument();

    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Status" }));
    const options = (await screen.findAllByRole("option")).map(
      (o) => o.textContent,
    );
    expect(options).toEqual(["All", "Open", "Closed", "Merged"]);

    fireEvent.click(screen.getByRole("option", { name: "Merged" }));
    await waitFor(() =>
      expect(list.mock.calls.at(-1)?.[0]?.searchParams.get("state")).toBe(
        "merged",
      ),
    );
  });

  it("filters the incidents by when they started", async () => {
    const list = vi.fn((_url: URL) => json(200, { result: { items: [] } }));
    vi.stubGlobal("fetch", stubApi({ "/api/v1/incidents": list }));

    renderWithClient(<Incidents />, "/", callTakerAuth);

    fireEvent.click(
      await screen.findByRole("button", { name: "Time range: Any time" }),
    );
    fireEvent.click(screen.getByRole("menuitem", { name: "Last 24 hours" }));

    await waitFor(() => {
      const start = list.mock.calls.at(-1)?.[0]?.searchParams.get("start");
      expect(start).toBeTruthy();
      expect(Date.now() - Date.parse(start ?? "")).toBeGreaterThan(
        23 * 3600_000,
      );
    });
    expect(await screen.findByText("No incident matches.")).toBeInTheDocument();
  });

  it("creates an incident and opens it", async () => {
    const created = incidentURN("01KBN6NEWINCIDENTNEWINCIDE");
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/incidents": (_, init) => {
          if (init?.method !== "POST") {
            return json(200, { result: { items: [] } });
          }
          expect(JSON.parse(String(init.body))).toEqual({
            number: "+16135550142",
          });
          return json(201, { result: { ...incident, id: created } });
        },
      }),
    );

    renderWithClient(
      <Routes>
        <Route path="/" element={<Incidents />} />
        <Route path="/incidents/:id" element={<p>Incident page</p>} />
      </Routes>,
      "/",
      callTakerAuth,
    );

    fireEvent.click(await screen.findByRole("button", { name: "Add" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Number" }), {
      target: { value: "+16135550142" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));

    expect(await screen.findByText("Incident page")).toBeInTheDocument();
  });

  it("lets an admin edit the retention", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/incidents": () => json(200, { result: { items: [] } }),
        "/api/v1/incidents/retention": () =>
          json(200, { result: { max_age_days: 31 } }),
      }),
    );

    renderWithClient(<Incidents />, "/");

    expect(await screen.findByText("31")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Edit retention" }),
    ).toBeEnabled();
  });

  it("maps the listed incidents on a wide screen", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: true,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
    }));
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/incidents": () => json(200, { result: { items: [incident] } }),
        [`/api/v1/incidents/${encodeURIComponent(incident.id)}`]: () =>
          json(200, { result: incident }),
      }),
    );

    renderWithClient(
      <Routes>
        <Route path="/" element={<Incidents />} />
        <Route path="/incidents/:id" element={<p>Incident page</p>} />
      </Routes>,
      "/",
      callTakerAuth,
    );

    const map = await screen.findByRole("region", {
      name: "Map of the incidents",
    });
    const row = (await screen.findByRole("link", { name: "JKMNPQRS" })).closest(
      "[role=row]",
    ) as HTMLElement;
    fireEvent.mouseEnter(row);
    expect(map).toHaveAttribute("data-active", incident.id);
    expect(
      screen.queryByRole("columnheader", { name: "Contacts" }),
    ).not.toBeInTheDocument();

    fireEvent.click(
      within(map).getByRole("button", { name: `Pin ${incident.id}` }),
    );
    expect(await screen.findByText("Incident page")).toBeInTheDocument();
  });
});
