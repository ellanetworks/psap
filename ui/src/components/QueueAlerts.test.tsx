import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import { useAvailabilityToggle } from "@/components/AvailabilityToggle";
import QueueAlerts from "@/components/QueueAlerts";
import { QueueProvider } from "@/contexts/QueueContext";
import type { Queue, QueueItem } from "@/queries/queue";
import { incidentURN } from "@/test/fixtures";
import { callTakerAuth, json, renderWithClient } from "@/test/render";

const started: string[] = [];

class FakeAudioContext {
  state = "running";
  sampleRate = 8000;
  destination = {};
  addEventListener() {}
  removeEventListener() {}
  resume() {
    return Promise.resolve();
  }
  createBuffer(_channels: number, length: number) {
    const data = new Float32Array(length);
    return { getChannelData: () => data };
  }
  createBufferSource() {
    return {
      buffer: null,
      loop: false,
      connect() {},
      disconnect() {},
      start() {
        started.push("start");
      },
      stop() {
        started.push("stop");
      },
    };
  }
}

const text: QueueItem = {
  kind: "text",
  incident_id: incidentURN("01KBN3W2D0ABCDEFGHJKMNPQRS"),
  call_id: null,
  text_id: 7,
  number: "15555550100",
  service: "911",
  text: "I cannot talk",
  located: false,
  waiting_since: new Date(Date.now() - 3000).toISOString(),
};

const queue = (over: Partial<Queue> = {}): Queue => ({
  version: 1,
  now: new Date().toISOString(),
  warning_after_seconds: 15,
  available: 1,
  items: [text],
  abandoned: [],
  ...over,
});

function serve(q: Queue, me = { available: true }) {
  const puts: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), "http://psap.test");
      if (url.pathname === "/api/v1/queue") {
        if (url.searchParams.has("version")) return new Promise(() => {});
        return json(200, { result: q });
      }
      if (url.pathname === "/api/v1/users/me") {
        return json(200, {
          result: { email: "taker@example.com", role_id: 2, ...me },
        });
      }
      if (url.pathname === "/api/v1/users/me/availability") {
        const body = JSON.parse(String(init?.body));
        puts.push(body);
        return json(200, {
          result: { email: "taker@example.com", role_id: 2, ...body },
        });
      }
      return json(404, { error: "not found" });
    }),
  );
  return puts;
}

function Toggle() {
  const { available, ready, toggle, dialog } = useAvailabilityToggle();
  return (
    <>
      <button type="button" disabled={!ready} onClick={toggle}>
        {available ? "Available" : "Not available"}
      </button>
      {dialog}
    </>
  );
}

const renderAlerts = () =>
  renderWithClient(
    <QueueProvider>
      <Toggle />
      <QueueAlerts />
      <Routes>
        <Route path="/incidents/:id" element={<p>Incident page</p>} />
        <Route path="*" element={<p>Other page</p>} />
      </Routes>
    </QueueProvider>,
    "/dashboard",
    callTakerAuth,
  );

describe("queue alerts", () => {
  beforeEach(() => {
    started.length = 0;
    vi.stubGlobal("AudioContext", FakeAudioContext);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    document.title = "";
  });

  it("shows a waiting text on every page, and opens it", async () => {
    serve(queue());
    renderAlerts();

    const banner = await screen.findByRole("alert");
    expect(banner).toHaveTextContent("Emergency text waiting");
    expect(document.title).toMatch(/^\(1\) /);
    expect(
      within(banner).queryByRole("button", { name: "Show all" }),
    ).not.toBeInTheDocument();

    fireEvent.click(within(banner).getByRole("button", { name: "Open" }));
    expect(await screen.findByText("Incident page")).toBeInTheDocument();
  });

  it("lists waiting and abandoned emergencies", async () => {
    serve(
      queue({
        abandoned: [
          {
            ...text,
            kind: "abandoned",
            call_id: 3,
            text_id: null,
            number: "+15555550199",
          },
        ],
      }),
    );
    renderAlerts();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "1 abandoned, not called back",
    );
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    expect(screen.queryByRole("status")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Show all" }));
    const list = await screen.findByRole("list", {
      name: "Waiting and abandoned emergencies",
    });
    expect(within(list).getByText("15555550100")).toBeInTheDocument();
    expect(within(list).getByText("+15555550199")).toBeInTheDocument();
    expect(within(list).getByText("Abandoned call")).toBeInTheDocument();
  });

  it("shows one desktop alert per emergency while the page is not in front", async () => {
    const shown: { title: string; body: string }[] = [];
    const closed: string[] = [];
    class FakeNotification {
      static permission = "granted";
      onclick: (() => void) | null = null;
      constructor(
        public title: string,
        public options: { body: string; tag: string },
      ) {
        shown.push({ title, body: options.body });
      }
      close() {
        closed.push(this.options.tag);
      }
    }
    vi.stubGlobal("Notification", FakeNotification);
    vi.spyOn(document, "hasFocus").mockReturnValue(false);
    serve(queue());
    renderAlerts();

    await waitFor(() =>
      expect(shown).toEqual([
        {
          title: "Emergency text waiting",
          body: "From 15555550100. Open Ella PSAP to handle it.",
        },
      ]),
    );
    fireEvent.focus(window);
    vi.spyOn(document, "hasFocus").mockReturnValue(true);
    fireEvent.focus(window);
    await waitFor(() => expect(closed).toEqual(["text:7"]));
    vi.spyOn(document, "hasFocus").mockReturnValue(false);
    fireEvent.blur(window);
    expect(shown).toHaveLength(1);
  });

  it("marks an emergency waiting too long", async () => {
    serve(
      queue({
        items: [
          {
            ...text,
            waiting_since: new Date(Date.now() - 20_000).toISOString(),
          },
        ],
      }),
    );
    renderAlerts();

    const banner = await screen.findByRole("alert");
    expect(banner).toHaveAttribute("data-late", "true");
    expect(banner).not.toHaveTextContent("too long");
  });

  it("neither shows nor rings for a call taker who is not available", async () => {
    serve(queue(), { available: false });
    renderAlerts();

    expect(
      await screen.findByRole("button", { name: /^Not available/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(document.title).not.toMatch(/^\(/);
    expect(started).toEqual([]);
  });

  it("rings for an available call taker", async () => {
    serve(queue());
    renderAlerts();

    await screen.findByRole("alert");
    await waitFor(() => expect(started).toContain("start"));
  });

  it("tells an available call taker about abandoned calls", async () => {
    serve(
      queue({
        items: [],
        abandoned: [{ ...text, kind: "abandoned", call_id: 3, text_id: null }],
      }),
    );
    renderAlerts();

    expect(await screen.findByRole("status")).toHaveTextContent(
      "An abandoned call is not called back yet.",
    );
  });

  it("reports a failed change of availability", async () => {
    serve(queue({ items: [] }));
    renderAlerts();
    await screen.findByRole("button", { name: /^Available/ });
    vi.mocked(fetch).mockImplementation(async () =>
      json(500, { error: "database down" }),
    );

    fireEvent.click(screen.getByRole("button", { name: /^Available/ }));
    fireEvent.click(
      await screen.findByRole("button", { name: "Become not available" }),
    );
    expect(
      await screen.findByText(/Could not change your availability/),
    ).toBeInTheDocument();
  });

  it("asks before the last available call taker becomes not available", async () => {
    const puts = serve(queue({ items: [] }));
    renderAlerts();

    fireEvent.click(await screen.findByRole("button", { name: /^Available/ }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("only available call taker");
    fireEvent.click(
      within(dialog).getByRole("button", { name: "Become not available" }),
    );
    await waitFor(() => expect(puts).toEqual([{ available: false }]));
  });
});
