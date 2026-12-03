import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import CallTakers from "@/pages/CallTakers";
import { incidentURN } from "@/test/fixtures";
import { json, renderWithClient, stubApi } from "@/test/render";

describe("Call Takers", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows who is online, available and on a call, and changes availability", async () => {
    const puts: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(
        stubApi({
          "/api/v1/call-takers": () =>
            json(200, {
              result: {
                items: [
                  {
                    email: "admin@example.com",
                    role_id: 1,
                    online: true,
                    available: true,
                    call: {
                      id: 4,
                      incident_id: incidentURN("01KBN3W2D0ABCDEFGHJKMNPQRS"),
                      number: "+15555550100",
                    },
                  },
                  {
                    email: "taker@example.com",
                    role_id: 2,
                    online: false,
                    available: false,
                    call: null,
                  },
                ],
              },
            }),
          "/api/v1/queue/settings": () =>
            json(200, { result: { warning_after_seconds: 15 } }),
          "/api/v1/users/taker%40example.com/availability": (_url, init) => {
            puts.push(JSON.parse(String(init?.body)));
            return json(200, { result: {} });
          },
        }),
      ),
    );

    renderWithClient(<CallTakers />, "/call-takers");

    expect(await screen.findByText("taker@example.com")).toBeInTheDocument();
    expect(screen.getByText("Online")).toBeInTheDocument();
    expect(screen.getByText("Offline")).toBeInTheDocument();
    expect(screen.getByText(/JKMNPQRS · \+15555550100/)).toBeInTheDocument();
    expect(await screen.findByText("15")).toBeInTheDocument();

    fireEvent.click(
      screen.getByRole("switch", {
        name: "Emergencies ring for taker@example.com",
      }),
    );
    await waitFor(() => expect(puts).toEqual([{ available: true }]));
  });
});
