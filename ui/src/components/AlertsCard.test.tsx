import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import AlertsCard from "@/components/AlertsCard";
import { renderWithClient } from "@/test/render";

describe("AlertsCard", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("turns on desktop alerts", async () => {
    const requestPermission = vi.fn(async () => "granted");
    vi.stubGlobal("Notification", { permission: "default", requestPermission });

    renderWithClient(<AlertsCard />);

    expect(screen.getByText(/Desktop alerts are off/)).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole("button", { name: "Turn On Desktop Alerts" }),
    );
    await waitFor(() => expect(requestPermission).toHaveBeenCalled());
    expect(
      await screen.findByText(/Desktop alerts are on/),
    ).toBeInTheDocument();
  });

  it("says when the browser blocks desktop alerts", () => {
    vi.stubGlobal("Notification", { permission: "denied" });

    renderWithClient(<AlertsCard />);

    expect(screen.getByText(/Desktop alerts are blocked/)).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Turn On Desktop Alerts" }),
    ).not.toBeInTheDocument();
  });
});
