import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import AvailabilityButton from "@/components/AvailabilityButton";
import QueueAlerts from "@/components/QueueAlerts";
import QueueButton from "@/components/QueueButton";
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

const renderAlerts = () =>
  renderWithClient(
    <QueueProvider>
      <AvailabilityButton />
      <QueueButton />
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
      screen.getByRole("button", { name: "Waiting emergencies: 1" }),
    ).toBeInTheDocument();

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

    fireEvent.click(
      await screen.findByRole("button", { name: "Waiting emergencies: 1" }),
    );
    const list = await screen.findByRole("list", {
      name: "Waiting and abandoned emergencies",
    });
    expect(within(list).getByText("15555550100")).toBeInTheDocument();
    expect(within(list).getByText("+15555550199")).toBeInTheDocument();
    expect(within(list).getByText("Abandoned call")).toBeInTheDocument();
    expect(
      screen.getByText("An abandoned call is not called back yet"),
    ).toBeInTheDocument();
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

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Waiting too long",
    );
  });

  it("rings only for an available call taker", async () => {
    serve(queue(), { available: false });
    renderAlerts();

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(
      await screen.findByRole("button", { name: /^Not available/ }),
    ).toBeInTheDocument();
    expect(started).toEqual([]);
  });

  it("rings for an available call taker", async () => {
    serve(queue());
    renderAlerts();

    await screen.findByRole("alert");
    await waitFor(() => expect(started).toContain("start"));
  });

  it("warns when nobody is available, and makes the call taker available", async () => {
    const puts = serve(queue({ items: [], available: 0 }), {
      available: false,
    });
    renderAlerts();

    expect(
      await screen.findByText(/No call taker is available/),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Make me available" }));
    await waitFor(() => expect(puts).toEqual([{ available: true }]));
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
