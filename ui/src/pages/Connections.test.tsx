import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import Connections from "@/pages/Connections";
import { json, renderWithClient, stubApi } from "@/test/render";

const renderAt = (path: string) =>
  renderWithClient(
    <Routes>
      <Route path="/connections" element={<Connections />} />
      <Route path="/connections/:tab" element={<Connections />} />
    </Routes>,
    path,
  );

afterEach(() => vi.unstubAllGlobals());

describe("Connections", () => {
  it("opens on the SIP trunks and switches to the SMSCs", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/sip-trunks": () => json(200, { result: { items: [] } }),
        "/api/v1/smscs": () => json(200, { result: { items: [] } }),
      }),
    );

    renderAt("/connections");

    expect(
      await screen.findByRole("heading", { name: "Connections" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { name: /SIP Trunks/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "SIP Trunks" })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    fireEvent.click(screen.getByRole("tab", { name: "SMSCs" }));

    expect(
      await screen.findByRole("heading", { name: /SMSCs/ }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: /SIP Trunks/ }),
    ).not.toBeInTheDocument();
  });
});
