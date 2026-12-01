import { afterEach, describe, expect, it, vi } from "vitest";
import { screen, within } from "@testing-library/react";
import LocationPanel from "@/components/LocationPanel";
import type { AMLReport } from "@/queries/aml";
import { json, renderWithClient, stubApi } from "@/test/render";

const report: AMLReport = {
  id: 1,
  latitude: 55.74317,
  longitude: -4.26881,
  radius: 12,
  time_of_positioning: "2026-12-01T12:00:00Z",
  confidence: 68,
  method: "G",
};

const stub = (newestFirst: AMLReport[]) =>
  vi.stubGlobal(
    "fetch",
    stubApi({
      "/api/v1/aml": () => json(200, { result: { items: newestFirst } }),
    }),
  );

const details = () => screen.getByRole("table", { name: "Location details" });

describe("LocationPanel", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows the location as the spec recommends", async () => {
    stub([report]);

    renderWithClient(<LocationPanel msisdn="15550001" />);

    expect(await screen.findByText("55.74317, -4.26881")).toBeInTheDocument();
    expect(
      within(details()).getByText("12 m, 68% confidence"),
    ).toBeInTheDocument();
    expect(within(details()).getByText("GNSS")).toBeInTheDocument();
    expect(within(details()).getAllByRole("row")).toHaveLength(4);
    expect(screen.getByText("Handset location (AML)")).toBeInTheDocument();
    expect(
      screen.getByRole("region", { name: "Map of the location" }),
    ).toBeInTheDocument();
  });

  it("says when the phone could not locate itself", async () => {
    stub([{ ...report, method: "N", latitude: 0, longitude: 0, radius: null }]);

    renderWithClient(<LocationPanel msisdn="15550001" />);

    expect(
      await screen.findByText("Unknown: the phone could not locate itself"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Map of the location" }),
    ).not.toBeInTheDocument();
  });

  it("keeps the last position when the latest report has none", async () => {
    stub([
      { ...report, id: 2, method: "N", latitude: 0, longitude: 0 },
      { ...report, id: 1, latitude: 3 },
    ]);

    renderWithClient(<LocationPanel msisdn="15550001" />);

    expect(await screen.findByText("3.00000, -4.26881")).toBeInTheDocument();
  });

  it("says when no location was received", async () => {
    stub([]);

    renderWithClient(<LocationPanel msisdn="15550001" />);

    expect(
      await screen.findByText("No location received."),
    ).toBeInTheDocument();
    expect(within(details()).getAllByText("—")).toHaveLength(4);
  });
});
