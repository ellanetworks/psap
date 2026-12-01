import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import CallDetail from "@/pages/CallDetail";
import Calls from "@/pages/Calls";
import { callTakerAuth, json, renderWithClient, stubApi } from "@/test/render";

vi.mock("@/components/CallMap", () => ({
  default: () => <div aria-label="Map of the location" />,
}));

const call = {
  id: 7,
  trunk: "ims",
  service: "urn:service:sos",
  callback: "+15555550100",
  state: "ringing",
  locations: [
    {
      shape: {
        type: "Circle",
        positions: [{ latitude: 45.42153, longitude: -75.69719 }],
        radius: 120,
      },
      method: "Cell",
      provided_by: "ims.example.com",
    },
    {
      civic: [
        { name: "RD", value: "Main St" },
        { name: "HNO", value: "123" },
      ],
    },
    { reference: "https://lis.example.com/l/1" },
  ],
  created_at: "2026-12-01T10:00:00Z",
  updated_at: "2026-12-01T10:00:00Z",
  ended_at: null,
};

afterEach(() => vi.unstubAllGlobals());

describe("Calls", () => {
  it("lists the calls for a call taker", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls": () => json(200, { result: { items: [call] } }),
      }),
    );

    renderWithClient(<Calls />, "/calls", callTakerAuth);

    expect(
      await screen.findByRole("link", { name: "+15555550100" }),
    ).toHaveAttribute("href", "/calls/7");
    expect(screen.getByText("Ringing")).toBeInTheDocument();
    expect(
      screen.getAllByRole("columnheader").map((h) => h.textContent),
    ).toEqual(["Callback number", "Service", "State", "Received"]);
    expect(
      screen.queryByRole("button", { name: "Edit call retention" }),
    ).not.toBeInTheDocument();
  });

  it("lets an admin change the call retention", async () => {
    const bodies: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls": () => json(200, { result: { items: [] } }),
        "/api/v1/calls/retention": (_url, init) => {
          if (init?.method === "PUT") {
            bodies.push(JSON.parse(String(init.body)));
            return json(200, { result: { max_age_days: 90 } });
          }
          return json(200, { result: { max_age_days: 31 } });
        },
      }),
    );

    renderWithClient(<Calls />, "/calls");

    const edit = await screen.findByRole("button", {
      name: "Edit call retention",
    });
    await waitFor(() => expect(edit).toBeEnabled());
    fireEvent.click(edit);
    const input = await screen.findByLabelText("Days", { exact: false });
    fireEvent.change(input, { target: { value: "90" } });
    fireEvent.click(screen.getByRole("button", { name: "Update" }));

    expect(await screen.findByText("90")).toBeInTheDocument();
    expect(bodies).toEqual([{ max_age_days: 90 }]);
  });

  it("shows the callback number and the location of a call", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({ "/api/v1/calls/7": () => json(200, { result: call }) }),
    );

    renderWithClient(
      <Routes>
        <Route path="/calls/:id" element={<CallDetail />} />
      </Routes>,
      "/calls/7",
      callTakerAuth,
    );

    expect(
      await screen.findByRole("heading", { name: "Calls / +15555550100" }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Map of the location")).toBeInTheDocument();
    expect(screen.getByText("45.42153, -75.69719")).toBeInTheDocument();
    expect(
      screen.getByText("within 120 m, 95% confidence"),
    ).toBeInTheDocument();
    expect(screen.getByText("123 Main St")).toBeInTheDocument();
    expect(
      screen.getByText("https://lis.example.com/l/1 (not fetched)"),
    ).toBeInTheDocument();
  });

  it("says what the network does not know", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls/7": () =>
          json(200, {
            result: {
              ...call,
              locations: [
                {
                  shape: {
                    type: "Point",
                    positions: [{ latitude: 1, longitude: 2, altitude: 30 }],
                  },
                },
                {
                  shape: {
                    type: "Circle",
                    positions: [{ latitude: 1, longitude: 2 }],
                    radius: 10,
                  },
                  confidence_unknown: true,
                },
              ],
            },
          }),
      }),
    );

    renderWithClient(
      <Routes>
        <Route path="/calls/:id" element={<CallDetail />} />
      </Routes>,
      "/calls/7",
      callTakerAuth,
    );

    expect(await screen.findByText("not given")).toBeInTheDocument();
    expect(screen.getByText("30 m")).toBeInTheDocument();
    expect(
      screen.getByText("within 10 m, confidence unknown"),
    ).toBeInTheDocument();
  });

  it("says when a call carries no location", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls/7": () =>
          json(200, { result: { ...call, callback: "", locations: [] } }),
      }),
    );

    renderWithClient(
      <Routes>
        <Route path="/calls/:id" element={<CallDetail />} />
      </Routes>,
      "/calls/7",
      callTakerAuth,
    );

    expect(
      await screen.findByText("The call carries no location."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Calls / Unknown caller" }),
    ).toBeInTheDocument();
  });
});
