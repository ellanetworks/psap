import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import Settings from "@/pages/Settings";
import { json, renderWithClient, stubApi } from "@/test/render";

describe("Settings", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("saves the retention", async () => {
    const put = vi.fn((_url: URL, init?: RequestInit) =>
      json(200, { result: JSON.parse(String(init?.body)) }),
    );
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/settings/retention": (url, init) =>
          init?.method === "PUT"
            ? put(url, init)
            : json(200, { result: { max_age_days: 7, max_calls: 10000 } }),
      }),
    );

    renderWithClient(<Settings />);

    const days = await screen.findByLabelText("Maximum age (days)");
    expect(days).toHaveValue(7);

    fireEvent.change(days, { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(put).toHaveBeenCalled());
    expect(JSON.parse(String(put.mock.calls[0][1]?.body))).toEqual({
      max_age_days: 30,
      max_calls: 10000,
    });
    expect(await screen.findByText("Retention saved")).toBeInTheDocument();
  });

  it("disables saving out of range", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/settings/retention": () =>
          json(200, { result: { max_age_days: 7, max_calls: 10000 } }),
      }),
    );

    renderWithClient(<Settings />);

    fireEvent.change(await screen.findByLabelText("Maximum calls"), {
      target: { value: "0" },
    });

    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(screen.getByText("Between 1 and 1000000")).toBeInTheDocument();
  });
});
