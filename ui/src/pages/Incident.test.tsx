import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import Incident from "@/pages/Incident";
import type { AMLReport } from "@/queries/aml";
import type { Call } from "@/queries/calls";
import type { Text } from "@/queries/texts";
import { incidentPath, type Note } from "@/queries/incidents";
import { incident, incidentAPI, incidentURN } from "@/test/fixtures";
import { FakePeer, stubMedia } from "@/test/media";
import { callTakerAuth, json, renderWithClient, stubApi } from "@/test/render";

vi.mock("@/components/CallMap", () => ({
  default: () => <section aria-label="Map of the location" />,
  NETWORK_COLOR: "red",
  HANDSET_COLOR: "blue",
  EMERGENCY_COLOR: "green",
}));

const abandoned: Call = {
  id: 7,
  incident_id: incident.id,
  direction: "in",
  placed_by: null,
  end_code: null,
  trunk: "ims",
  service: "urn:service:sos",
  callback_of: null,
  number: "+15555550100",
  state: "abandoned",
  locations: [
    {
      shape: {
        type: "Circle",
        positions: [{ latitude: 45.4, longitude: -75.7 }],
        radius: 50,
      },
      method: "Cell",
    },
  ],
  answered_by: null,
  answered_at: null,
  created_at: "2026-12-01T10:00:00Z",
  updated_at: "2026-12-01T10:00:10Z",
  ended_at: "2026-12-01T10:00:10Z",
  cut_off_by: null,
  cut_off_at: null,
};

const callback: Call = {
  ...abandoned,
  id: 8,
  direction: "out",
  callback_of: 7,
  service: "",
  placed_by: "taker@example.com",
  state: "unanswered",
  end_code: 486,
  locations: [],
  created_at: "2026-12-01T10:02:00Z",
};

const text: Text = {
  id: 3,
  incident_id: incident.id,
  direction: "in",
  number: "15555550100",
  emergency_number: "911",
  smsc: "ella-smsc",
  encoding: "gsm7",
  text: "I cannot talk",
  status: "received",
  error: "",
  parts: [],
  created_at: "2026-12-01T10:01:00Z",
  updated_at: "2026-12-01T10:01:00Z",
};

const report: AMLReport = {
  id: 1,
  latitude: 55.74317,
  longitude: -4.26881,
  radius: 12,
  time_of_positioning: "2026-12-01T12:00:00Z",
  confidence: 68,
  method: "G",
};

const codes = {
  types: [
    { code: "CARDIAC", label: "Cardiac Problems" },
    { code: "FSTRU", label: "Includes Sheds, Attached Garages, House Fires" },
  ],
  dispositions: [
    { code: "handled", label: "Handled by the call taker" },
    { code: "misdial", label: "Misdial, no emergency" },
  ],
};

function serve(
  overrides: Record<string, (url: URL, init?: RequestInit) => Response> = {},
  calls: Call[] = [abandoned, callback],
  aml: AMLReport[] = [report],
) {
  vi.stubGlobal(
    "fetch",
    stubApi({
      [incidentAPI(incident.id)]: () => json(200, { result: incident }),
      "/api/v1/calls": () => json(200, { result: { items: calls } }),
      "/api/v1/texts": () => json(200, { result: { items: [text] } }),
      [incidentAPI(incident.id, "/aml")]: () =>
        json(200, { result: { items: aml } }),
      [incidentAPI(incident.id, "/notes")]: () =>
        json(200, { result: { items: [] } }),
      [incidentAPI(incident.id, "/entries")]: () =>
        json(200, { result: { items: [] } }),
      "/api/v1/incidents/codes": () => json(200, { result: codes }),
      "/api/v1/incidents": () => json(200, { result: { items: [incident] } }),
      ...overrides,
    }),
  );
}

const field = async (label: string) => {
  const summary = await screen.findByLabelText("Incident summary");
  const term = await within(summary).findByText(label, { selector: "dt" });
  return term.nextElementSibling?.textContent;
};

const renderIncident = () =>
  renderWithClient(
    <Routes>
      <Route path="/incidents/:id" element={<Incident />} />
    </Routes>,
    incidentPath(incident.id),
    callTakerAuth,
  );

afterEach(() => {
  vi.unstubAllGlobals();
  FakePeer.last = null;
});

describe("Incident", () => {
  it("shows the calls, texts and locations of the incident", async () => {
    serve();

    renderIncident();

    expect(
      await screen.findByText("Emergency call from +15555550100"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Copy the incident ID" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Incidents / JKMNPQRS" }),
    ).toBeInTheDocument();
    const out = screen.getByRole("article", { name: "Call 8" });
    expect(
      within(out).getByText("Callback to +15555550100"),
    ).toBeInTheDocument();
    expect(within(out).getByText("Not answered")).toBeInTheDocument();
    expect(within(out).getByText(/ · busy$/)).toBeInTheDocument();
    expect(within(out).queryByText(/SIP/)).not.toBeInTheDocument();
    expect(await screen.findByText("I cannot talk")).toBeInTheDocument();
    expect(
      screen.getByText("15555550100 texted 911 through ella-smsc"),
    ).toBeInTheDocument();

    const aml = await screen.findByRole("table", {
      name: "Handset location (AML)",
    });
    expect(within(aml).getByText("55.74317, -4.26881")).toBeInTheDocument();
    expect(within(aml).getByText("within 12 m")).toBeInTheDocument();
    expect(
      screen.getByRole("table", {
        name: "Location 1 of the call from +15555550100",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Sent with a call")).toBeInTheDocument();
  });

  it("puts the controls of a call in progress next to Call back", async () => {
    serve({}, [
      abandoned,
      {
        ...callback,
        state: "answered",
        end_code: null,
        placed_by: "taker@example.com",
        answered_by: "taker@example.com",
        answered_at: "2026-12-01T10:02:00Z",
      },
    ]);

    renderIncident();

    const controls = await screen.findByLabelText("Call controls");
    await waitFor(() =>
      expect(
        within(controls).getByRole("button", { name: "Hang up" }),
      ).toBeEnabled(),
    );
    expect(
      within(controls).getByRole("button", { name: "Call back" }),
    ).toBeDisabled();
    expect(
      within(screen.getByRole("article", { name: "Call 8" })).queryByRole(
        "button",
      ),
    ).not.toBeInTheDocument();
  });

  it("shows calls and texts in one history, in order", async () => {
    serve();

    renderIncident();

    const history = await screen.findByRole("log", {
      name: "Calls and texts",
    });
    await within(history).findByText("I cannot talk");
    const order = [
      ...history.querySelectorAll(
        "article, p, [class*=MuiTypography-subtitle2]",
      ),
    ]
      .map((e) => e.textContent ?? "")
      .filter((t) => /Emergency call from|I cannot talk|Callback to/.test(t));
    expect(order[0]).toMatch(/Emergency call from/);
    expect(order.findIndex((t) => t.includes("I cannot talk"))).toBeLessThan(
      order.findIndex((t) => t.includes("Callback to")),
    );
  });

  it("calls the caller back without leaving the incident", async () => {
    stubMedia();
    const placed = vi.fn(() =>
      json(201, { result: { id: 9, sdp: "v=0 psap answer" } }),
    );
    serve({ "/api/v1/calls/7/callback": placed });

    renderIncident();

    const button = await screen.findByRole("button", { name: "Call back" });
    await waitFor(() => expect(button).toBeEnabled());
    fireEvent.click(button);

    await waitFor(() => expect(placed).toHaveBeenCalled());
    expect(FakePeer.last?.remote).toEqual({
      type: "answer",
      sdp: "v=0 psap answer",
    });
    expect(
      screen.getByText("Emergency call from +15555550100"),
    ).toBeInTheDocument();
  });

  it("offers no callback while a call is in progress", async () => {
    serve({}, [abandoned, { ...callback, state: "calling", end_code: null }]);

    renderIncident();

    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Close incident" }),
      ).toBeDisabled(),
    );
    expect(screen.getByRole("button", { name: "Call back" })).toBeDisabled();
  });

  it("offers no callback without a number", async () => {
    serve(
      {
        [incidentAPI(incident.id)]: () =>
          json(200, {
            result: { ...incident, numbers: ["sip:ue@ims.example.com"] },
          }),
      },
      [{ ...abandoned, number: "sip:ue@ims.example.com" }],
    );

    renderIncident();

    expect(
      await screen.findByText("Emergency call from sip:ue@ims.example.com"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Call back" })).toBeDisabled();
  });

  it("calls the number of an incident without a call", async () => {
    stubMedia();
    const placed = vi.fn((_: URL, init?: RequestInit) => {
      expect(JSON.parse(String(init?.body))).toEqual({
        number: "+15555550100",
        sdp: "v=0 browser offer",
      });
      return json(201, { result: { id: 9, sdp: "v=0 psap answer" } });
    });
    serve({ [incidentAPI(incident.id, "/call")]: placed }, []);

    renderIncident();

    const button = await screen.findByRole("button", { name: "Call" });
    expect(screen.getByText("Calls +15555550100")).toBeInTheDocument();
    fireEvent.click(button);

    await waitFor(() => expect(placed).toHaveBeenCalled());
    expect(FakePeer.last?.remote).toEqual({
      type: "answer",
      sdp: "v=0 psap answer",
    });
  });

  it("lists the open incidents of the same caller first when merging", async () => {
    const same = {
      ...incident,
      id: incidentURN("01KBN4AAAAAAAAAAAAAAAAAAAA"),
      created_at: "2026-12-01T11:00:00Z",
    };
    const other = {
      ...incident,
      id: incidentURN("01KBN5CCCCCCCCCCCCCCCCCCCC"),
      numbers: ["+15550009"],
    };
    serve({
      "/api/v1/incidents": () =>
        json(200, { result: { items: [other, incident, same] } }),
    });

    renderIncident();

    expect(
      await screen.findByText("Emergency call from +15555550100"),
    ).toBeInTheDocument();
    expect(screen.queryByText(/is also open for/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Merge with…" }));
    const list = await screen.findByRole("list", { name: "Open incidents" });
    await within(list).findByText(/AAAAAAAA/);
    const rows = within(list).getAllByRole("button");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringMatching(/AAAAAAAA.*Same caller/),
      expect.not.stringMatching(/Same caller/),
    ]);
  });

  it.each([
    ["an older", "2026-12-01T09:00:00Z", "DDDDDDDD"],
    ["a newer", "2026-12-01T23:00:00Z", "JKMNPQRS"],
  ])(
    "merges the incident with %s open incident under the older ID",
    async (_, created, kept) => {
      const other = {
        ...incident,
        id: incidentURN("01KBN7DDDDDDDDDDDDDDDDDDDD"),
        numbers: ["+15550777"],
        created_at: created,
      };
      const merge = vi.fn((_url: URL, init?: RequestInit) => {
        expect(JSON.parse(String(init?.body))).toEqual({ with: other.id });
        return json(200, {
          result: kept === "DDDDDDDD" ? other : incident,
        });
      });
      serve({
        "/api/v1/incidents": () =>
          json(200, { result: { items: [incident, other] } }),
        [incidentAPI(incident.id, "/merge")]: merge,
      });

      renderWithClient(
        <Routes>
          <Route path="/incidents/:id" element={<Incident />} />
        </Routes>,
        incidentPath(incident.id),
        callTakerAuth,
      );

      fireEvent.click(
        await screen.findByRole("button", { name: "Merge with…" }),
      );
      const list = await screen.findByRole("list", { name: "Open incidents" });
      expect(within(list).queryByText(/JKMNPQRS/)).not.toBeInTheDocument();
      fireEvent.click(await within(list).findByText(/DDDDDDDD · \+15550777/));
      fireEvent.click(
        screen.getByRole("button", { name: `Merge into ${kept}` }),
      );

      await waitFor(() => expect(merge).toHaveBeenCalled());
    },
  );

  it("replies by text to a caller who only called", async () => {
    const sent = vi.fn((_: URL, init?: RequestInit) => {
      expect(JSON.parse(String(init?.body))).toEqual({
        to: "15555550100",
        text: "Are you safe?",
        incident_id: incident.id,
      });
      return json(201, { result: {} });
    });
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, { result: { ...incident, texts: 0 } }),
      "/api/v1/texts": (_url, init) =>
        init?.method === "POST"
          ? sent(_url, init)
          : json(200, { result: { items: [] } }),
    });

    renderIncident();

    const reply = await screen.findByRole("textbox", { name: "Reply" });
    fireEvent.change(reply, { target: { value: "Are you safe?" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => expect(sent).toHaveBeenCalled());
    expect(
      screen.queryByRole("button", { name: "Send a text" }),
    ).not.toBeInTheDocument();
  });

  it("adds a note", async () => {
    const note: Note = {
      id: 1,
      author: "taker@example.com",
      text: "Smoke on the second floor",
      created_at: "2026-12-01T10:01:30Z",
    };
    let notes: Note[] = [];
    const add = vi.fn((_: URL, init?: RequestInit) => {
      expect(JSON.parse(String(init?.body))).toEqual({ text: note.text });
      notes = [note];
      return json(201, { result: note });
    });
    serve({
      [incidentAPI(incident.id, "/notes")]: (url, init) =>
        init?.method === "POST"
          ? add(url, init)
          : json(200, { result: { items: notes } }),
    });

    renderIncident();

    const log = await screen.findByRole("log", {
      name: "Notes of the incident",
    });
    await within(log).findByText("No note yet.");
    fireEvent.change(screen.getByRole("textbox", { name: "Note" }), {
      target: { value: note.text },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));

    await waitFor(() => expect(add).toHaveBeenCalled());
    expect(
      await within(log).findByRole("article", {
        name: "Note by taker@example.com",
      }),
    ).toHaveTextContent(note.text);
    expect(screen.getByRole("textbox", { name: "Reply" })).toHaveValue("");
    expect(
      within(screen.getByRole("log", { name: "Calls and texts" })).queryByText(
        note.text,
      ),
    ).not.toBeInTheDocument();
  });

  it("takes notes on a closed incident, without replies", async () => {
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, {
          result: {
            ...incident,
            state: "closed",
            closed_by: "taker@example.com",
            closed_at: "2026-12-01T11:00:00Z",
          },
        }),
    });

    renderIncident();

    expect(
      await screen.findByRole("textbox", { name: "Note" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "Reply" }),
    ).not.toBeInTheDocument();
  });

  it("sums up the incident under its title", async () => {
    serve({}, [
      { ...abandoned, service: "urn:service:sos.police" },
      {
        ...callback,
        state: "answered",
        placed_by: "other@example.com",
        answered_at: "2026-12-01T10:02:05Z",
        ended_at: null,
      },
    ]);

    renderIncident();

    await waitFor(async () =>
      expect(await field("On the call")).toBe("other@example.com"),
    );
    expect(await field("Caller")).toBe("+15555550100");
    expect(await field("Service")).toBe("Police");
    expect(await field("Duration")).toMatch(
      /^(\d+ h \d\d min|(\d+ min )?\d+ s)$/,
    );
    expect(await field("Closed")).toBe("—");
    expect(await field("Disposition")).toBe("—");
    expect(screen.getByText("Open")).toBeInTheDocument();
  });

  it("gives how long a closed incident lasted, and who closed it", async () => {
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, {
          result: {
            ...incident,
            state: "closed",
            closed_by: "taker@example.com",
            closed_at: "2026-12-01T10:32:10Z",
          },
        }),
    });

    renderIncident();

    expect(await field("Duration")).toBe("32 minutes");
    expect(await field("Closed")).toMatch(/ by taker@example\.com$/);
    expect(await field("On the call")).toBe("—");
  });

  it("links to another open incident of the caller", async () => {
    const other = {
      ...incident,
      id: incidentURN("01KBN2BBBBBBBBBBBBBBBBBBBB"),
      created_at: "2026-12-01T09:00:00Z",
    };
    serve({
      "/api/v1/incidents": () =>
        json(200, { result: { items: [incident, other] } }),
    });

    renderIncident();

    const summary = await screen.findByLabelText("Incident summary");
    expect(
      await within(summary).findByRole("link", { name: "BBBBBBBB" }),
    ).toHaveAttribute(
      "href",
      incidentPath(incidentURN("01KBN2BBBBBBBBBBBBBBBBBBBB")),
    );
    expect(
      within(summary).queryByRole("button", { name: "Merge" }),
    ).not.toBeInTheDocument();
  });

  it("groups the locations of a call and names each by how it was found", async () => {
    serve({}, [
      {
        ...abandoned,
        locations: [
          { ...abandoned.locations[0], provided_by: "ims.example.com" },
          {
            civic: [
              { name: "HNO", value: "111" },
              { name: "RD", value: "Wellington St" },
            ],
            method: "Manual",
          },
        ],
      },
    ]);

    renderIncident();

    const call = await screen.findByRole("region", {
      name: /^From the call from \+15555550100 at /,
    });
    expect(
      within(call).getByText("Position · cell antenna"),
    ).toBeInTheDocument();
    expect(within(call).getByText("Address · on file")).toBeInTheDocument();
    expect(within(call).queryByText("Method")).not.toBeInTheDocument();
    expect(within(call).queryByText("ims.example.com")).not.toBeInTheDocument();
    expect(within(call).queryByText("Sent with")).not.toBeInTheDocument();
  });

  it("sets the emergency location by hand", async () => {
    const put = vi.fn((_: URL, init?: RequestInit) => {
      expect(init?.method).toBe("PUT");
      expect(JSON.parse(String(init?.body))).toEqual({
        shape: {
          type: "Point",
          positions: [{ latitude: 45.42, longitude: -75.69 }],
        },
        civic: [
          { name: "HNO", value: "12" },
          { name: "RD", value: "Main St" },
          { name: "A3", value: "Ottawa" },
          { name: "country", value: "CA" },
        ],
        verified: true,
        source: { kind: "manual" },
      });
      return json(200, { result: incident });
    });
    serve({ [incidentAPI(incident.id, "/location")]: put });

    renderIncident();

    const block = await screen.findByRole("region", {
      name: "Emergency location",
    });
    expect(within(block).getByText("Not set.")).toBeInTheDocument();
    fireEvent.click(within(block).getByRole("button", { name: "Change" }));

    const dialog = await screen.findByRole("dialog");
    const type = (label: string, value: string) =>
      fireEvent.change(within(dialog).getByLabelText(label), {
        target: { value },
      });
    type("Number", "12");
    type("Street", "Main St");
    type("City", "Ottawa");
    type("Country", "ca");
    type("Latitude", "45.42, -75.69");
    expect(within(dialog).getByLabelText("Longitude")).toHaveValue("-75.69");
    fireEvent.click(within(dialog).getByLabelText("Verified"));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(put).toHaveBeenCalled());
  });

  it("starts the emergency location from a caller location", async () => {
    const put = vi.fn((_: URL, init?: RequestInit) => {
      expect(JSON.parse(String(init?.body))).toEqual({
        shape: abandoned.locations[0].shape,
        civic: [],
        verified: false,
        source: { kind: "call", call_id: 7, index: 0 },
      });
      return json(200, { result: incident });
    });
    serve({ [incidentAPI(incident.id, "/location")]: put });

    renderIncident();

    const block = await screen.findByRole("region", {
      name: "Emergency location",
    });
    fireEvent.click(within(block).getByRole("button", { name: "Change" }));
    const picker = await screen.findByRole("combobox", {
      name: "Start from a caller location",
    });
    fireEvent.mouseDown(picker);
    fireEvent.click(
      await screen.findByRole("option", {
        name: /^Call at .* · Position · cell antenna · /,
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("Latitude")).toHaveValue("45.4");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(put).toHaveBeenCalled());
  });

  it("shows and clears the emergency location", async () => {
    const located = {
      ...incident,
      location: {
        shape: null,
        civic: [
          { name: "HNO", value: "12" },
          { name: "RD", value: "Main St" },
        ],
        method: "Manual",
        verified: false,
        source: { kind: "manual" as const },
        set_by: "taker@example.com",
        set_at: "2026-12-01T10:03:00Z",
      },
    };
    const clear = vi.fn(() => json(200, { result: incident }));
    serve({
      [incidentAPI(incident.id)]: () => json(200, { result: located }),
      [incidentAPI(incident.id, "/location")]: clear,
    });

    renderIncident();

    const block = await screen.findByRole("region", {
      name: "Emergency location",
    });
    expect(await within(block).findByText("12 Main St")).toBeInTheDocument();
    expect(
      within(block).getByRole("button", { name: "Verify" }),
    ).toHaveAttribute("aria-pressed", "false");
    expect(await field("Emergency location")).toBe("12 Main St (not verified)");
    fireEvent.click(within(block).getByRole("button", { name: "Clear" }));
    fireEvent.click(await screen.findByRole("button", { name: "Clear" }));

    await waitFor(() => expect(clear).toHaveBeenCalled());
  });

  it("confirms the emergency location in one click", async () => {
    const location = {
      shape: {
        type: "Circle" as const,
        positions: [{ latitude: 45.4, longitude: -75.7 }],
        radius: 180,
      },
      civic: [],
      method: "Cell",
      verified: false,
      source: { kind: "call" as const, call_id: 7, index: 0 },
      set_by: "taker@example.com",
      set_at: "2026-12-01T10:03:00Z",
    };
    const put = vi.fn((_: URL, init?: RequestInit) => {
      expect(JSON.parse(String(init?.body))).toEqual({
        shape: location.shape,
        civic: [],
        verified: true,
        source: location.source,
      });
      return json(200, { result: incident });
    });
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, { result: { ...incident, location } }),
      [incidentAPI(incident.id, "/location")]: put,
    });

    renderIncident();

    const block = await screen.findByRole("region", {
      name: "Emergency location",
    });
    expect(
      await within(block).findByText("45.40000, -75.70000 · within 180 m"),
    ).toBeInTheDocument();
    expect(
      within(block).queryByText(/taker@example\.com/),
    ).not.toBeInTheDocument();
    const verify = within(block).getByRole("button", { name: "Verify" });
    expect(verify).toHaveAttribute("aria-pressed", "false");
    fireEvent.click(verify);

    await waitFor(() => expect(put).toHaveBeenCalled());
  });

  it("keeps the emergency location of a closed incident read only", async () => {
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, {
          result: {
            ...incident,
            state: "closed",
            closed_by: "taker@example.com",
            closed_at: "2026-12-01T11:00:00Z",
          },
        }),
    });

    renderIncident();

    const block = await screen.findByRole("region", {
      name: "Emergency location",
    });
    for (const name of ["Verify", "Clear", "Change"])
      expect(within(block).getByRole("button", { name })).toBeDisabled();
  });

  it("marks an answered call as cut off", async () => {
    const answered: Call = {
      ...abandoned,
      state: "ended",
      answered_by: "taker@example.com",
      answered_at: "2026-12-01T10:00:05Z",
    };
    const cut = vi.fn(() =>
      json(200, {
        result: { ...answered, cut_off_by: "taker@example.com" },
      }),
    );
    serve({ "/api/v1/calls/7/cut-off": cut }, [answered]);

    renderIncident();

    const row = await screen.findByRole("article", { name: "Call 7" });
    fireEvent.click(within(row).getByRole("button", { name: "Cut off" }));

    await waitFor(() => expect(cut).toHaveBeenCalled());
  });

  it("shows a call marked cut off", async () => {
    serve({}, [
      {
        ...abandoned,
        state: "ended",
        answered_by: "taker@example.com",
        answered_at: "2026-12-01T10:00:05Z",
        cut_off_by: "taker@example.com",
        cut_off_at: "2026-12-01T10:01:00Z",
      },
    ]);

    renderIncident();

    const row = await screen.findByRole("article", { name: "Call 7" });
    expect(within(row).getByText("Cut off")).toBeInTheDocument();
    expect(
      within(row).getByText(/marked cut off by taker@example\.com/),
    ).toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
  });

  it("closes the incident with a disposition", async () => {
    const close = vi.fn((_url: URL, _init?: RequestInit) =>
      json(200, { result: { ...incident, state: "closed" } }),
    );
    serve({ [incidentAPI(incident.id, "/close")]: close });

    renderIncident();

    fireEvent.click(
      await screen.findByRole("button", { name: "Close incident" }),
    );
    const dialog = await screen.findByRole("dialog");
    const confirm = within(dialog).getByRole("button", { name: "Close" });
    expect(confirm).toBeDisabled();

    fireEvent.mouseDown(within(dialog).getByRole("combobox"));
    fireEvent.click(
      await screen.findByRole("option", { name: "Misdial, no emergency" }),
    );
    fireEvent.change(within(dialog).getByLabelText("Closing note"), {
      target: { value: " Wrong number " },
    });
    fireEvent.click(confirm);

    await waitFor(() => expect(close).toHaveBeenCalled());
    expect(JSON.parse(String(close.mock.calls[0][1]?.body))).toEqual({
      disposition: "misdial",
      note: "Wrong number",
    });
  });

  it("sets the type", async () => {
    const put = vi.fn((_url: URL, _init?: RequestInit) =>
      json(200, { result: incident }),
    );
    serve({ [incidentAPI(incident.id, "/type")]: put });

    renderIncident();

    fireEvent.click(await screen.findByRole("button", { name: "Change type" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Type"), {
      target: { value: "fstru" },
    });
    fireEvent.click(await screen.findByRole("option", { name: /House Fires/ }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(put).toHaveBeenCalled());
    expect(JSON.parse(String(put.mock.calls[0][1]?.body))).toEqual({
      type: "FSTRU",
    });
  });

  it("shows the type, the disposition and the history", async () => {
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, {
          result: {
            ...incident,
            state: "closed",
            closed_at: "2026-12-01T10:10:00Z",
            closed_by: "taker@example.com",
            type: "CARDIAC",
            type_label: "Cardiac Problems",
            disposition: "handled",
            disposition_label: "Handled by the call taker",
          },
        }),
      [incidentAPI(incident.id, "/entries")]: () =>
        json(200, {
          result: {
            items: [
              {
                kind: "type",
                actor: "taker@example.com",
                code: "CARDIAC",
                label: "Cardiac Problems",
                incident: null,
                location: null,
                created_at: "2026-12-01T10:03:00Z",
              },
              {
                kind: "closed",
                actor: "taker@example.com",
                code: "handled",
                label: "Handled by the call taker",
                incident: null,
                location: null,
                created_at: "2026-12-01T10:10:00Z",
              },
              {
                kind: "reopened",
                actor: null,
                code: null,
                label: null,
                incident: null,
                location: null,
                created_at: "2026-12-01T10:11:00Z",
              },
            ],
          },
        }),
    });

    renderIncident();

    expect(await field("Type")).toBe("Cardiac Problems");
    expect(await field("Disposition")).toBe("Handled by the call taker");
    expect(screen.getByRole("button", { name: "Change type" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Merge with…" })).toBeDisabled();
    expect(screen.getByLabelText("Reply")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Send" })).toBeDisabled();
    const log = screen.getByRole("log", { name: "Notes of the incident" });
    expect(
      await within(log).findByText(
        /^Type set to Cardiac Problems by taker@example\.com/,
      ),
    ).toBeInTheDocument();
    expect(
      within(log).getByText(
        /^Closed by taker@example\.com: Handled by the call taker/,
      ),
    ).toBeInTheDocument();
    expect(
      within(log).getByText(/^Reopened by a new call or text/),
    ).toBeInTheDocument();
  });

  it("reopens a closed incident", async () => {
    const reopen = vi.fn(() => json(200, { result: incident }));
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, {
          result: {
            ...incident,
            state: "closed",
            closed_by: "taker@example.com",
            closed_at: "2026-12-01T11:00:00Z",
          },
        }),
      [incidentAPI(incident.id, "/reopen")]: reopen,
    });

    renderIncident();

    fireEvent.click(
      await screen.findByRole("button", { name: "Reopen incident" }),
    );
    expect(reopen).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByRole("button", { name: "Reopen" }));

    await waitFor(() => expect(reopen).toHaveBeenCalled());
    expect(
      screen.queryByRole("button", { name: "Close incident" }),
    ).not.toBeInTheDocument();
  });

  it("keeps a closed incident read only", async () => {
    serve({
      [incidentAPI(incident.id)]: () =>
        json(200, {
          result: {
            ...incident,
            state: "merged",
            merged_into: incidentURN("01KBN2BBBBBBBBBBBBBBBBBBBB"),
            closed_by: "taker@example.com",
            closed_at: "2026-12-01T11:00:00Z",
          },
        }),
    });

    renderIncident();

    expect(
      await screen.findByRole("link", { name: "Merged into BBBBBBBB →" }),
    ).toHaveAttribute(
      "href",
      incidentPath(incidentURN("01KBN2BBBBBBBBBBBBBBBBBBBB")),
    );
    expect(await screen.findByText("I cannot talk")).toBeInTheDocument();
    expect(screen.queryByLabelText("Incident actions")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Reopen incident" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "Reply" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "Note" }),
    ).not.toBeInTheDocument();
  });

  it("says when the phone could not locate itself", async () => {
    serve(
      {},
      [{ ...abandoned, locations: [] }],
      [{ ...report, method: "N", latitude: 0, longitude: 0, radius: null }],
    );

    renderIncident();

    expect(
      await screen.findByText("Unknown: the phone could not locate itself"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Map of the location" }),
    ).not.toBeInTheDocument();
  });

  it("says when no location was received", async () => {
    serve({}, [{ ...abandoned, locations: [] }], []);

    renderIncident();

    expect(
      await screen.findByText("No location received."),
    ).toBeInTheDocument();
  });
});
