import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import AuditLogs from "@/pages/AuditLogs";
import { page } from "@/test/fixtures";
import { json, renderWithClient, stubApi } from "@/test/render";

const log = {
  id: 1,
  timestamp: "2026-12-04T17:00:00Z",
  user: "taker@example.com",
  action: "close_incident",
  ip: "10.0.0.1",
  details: "Incident urn:emergency:uid:incidentid:x:psap closed: handled",
};

function serve() {
  const queries: URLSearchParams[] = [];
  const put = vi.fn((_url: URL, init?: RequestInit) =>
    json(200, { result: JSON.parse(String(init?.body)) }),
  );
  vi.stubGlobal(
    "fetch",
    stubApi({
      "/api/v1/logs/audit": (url) => {
        queries.push(url.searchParams);
        return json(200, { result: page([log]) });
      },
      "/api/v1/logs/audit/filters": () =>
        json(200, {
          result: {
            users: ["admin@example.com", "former@example.com"],
            actions: ["auth_login", "close_incident"],
          },
        }),
      "/api/v1/logs/audit/retention": (url, init) =>
        init?.method === "PUT"
          ? put(url, init)
          : json(200, { result: { days: 31 } }),
    }),
  );
  return { queries, put };
}

afterEach(() => vi.unstubAllGlobals());

describe("AuditLogs", () => {
  it("lists who did what, filtered by the user in the address", async () => {
    const { queries } = serve();

    renderWithClient(<AuditLogs />, "/audit-logs?user=taker%40example.com");

    expect(await screen.findByText("close_incident")).toBeInTheDocument();
    expect(screen.getByText("taker@example.com")).toBeInTheDocument();
    expect(screen.getByLabelText("User")).toHaveValue("taker@example.com");
    expect(queries[0].get("user")).toBe("taker@example.com");
    expect(queries[0].get("page")).toBe("1");
  });

  it("filters by an action in the logs, and suggests every user in them", async () => {
    const { queries } = serve();

    renderWithClient(<AuditLogs />, "/audit-logs");

    await screen.findByText("close_incident", {
      selector: ".MuiDataGrid-cell, .MuiDataGrid-cell *",
    });
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Action" }));
    fireEvent.click(await screen.findByRole("option", { name: "auth_login" }));

    await waitFor(() =>
      expect(queries.at(-1)?.get("action")).toBe("auth_login"),
    );

    fireEvent.mouseDown(screen.getByRole("combobox", { name: "User" }));
    expect(
      await screen.findByRole("option", { name: "former@example.com" }),
    ).toBeInTheDocument();
  });

  it("edits the retention", async () => {
    const { put } = serve();

    renderWithClient(<AuditLogs />, "/audit-logs");

    const edit = await screen.findByRole("button", {
      name: "Edit audit log retention",
    });
    await waitFor(() => expect(edit).toBeEnabled());
    fireEvent.click(edit);
    const dialog = await screen.findByRole("dialog");
    const days = within(dialog).getByRole("spinbutton");
    fireEvent.change(days, { target: { value: "365" } });
    fireEvent.click(
      within(dialog).getByRole("button", { name: /Update|Save/ }),
    );

    await waitFor(() => expect(put).toHaveBeenCalled());
    expect(JSON.parse(String(put.mock.calls[0][1]?.body))).toEqual({
      days: 365,
    });
  });
});
