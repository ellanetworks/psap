import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import SMSCs from "@/pages/SMSCs";
import { NO_TLS, type SMSC } from "@/queries/smscs";
import { json, renderWithClient, stubApi } from "@/test/render";

const smsc: SMSC = {
  name: "ella-smsc",
  enabled: true,
  addresses: ["10.0.0.1:2775"],
  texts: { system_id: "tcc", password: "secret" },
  aml: { system_id: "aml", password: "secret" },
  tls: NO_TLS,
  sessions: [
    {
      account: "texts",
      address: "10.0.0.1:2775",
      status: "bound",
      since: "",
      smsc_system_id: "EllaSMSC",
      last_error: "",
      last_error_at: null,
      next_attempt: null,
    },
    {
      account: "aml",
      address: "10.0.0.1:2775",
      status: "disconnected",
      since: "",
      smsc_system_id: "",
      last_error: "bind refused",
      last_error_at: null,
      next_attempt: null,
    },
  ],
  created_at: "",
};

describe("SMSCs", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("lists the SMSCs with their status", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": () =>
          json(200, {
            result: {
              items: [
                smsc,
                {
                  ...smsc,
                  name: "off",
                  aml: null,
                  enabled: false,
                  sessions: [],
                },
              ],
            },
          }),
      }),
    );

    renderWithClient(<SMSCs />, "/");

    expect(await screen.findByText("Partly bound")).toBeInTheDocument();
    expect(screen.getByText("Disabled")).toBeInTheDocument();
    expect(screen.getAllByText("Texts")).toHaveLength(2);
    expect(screen.getAllByText("AML")).toHaveLength(1);
    expect(
      screen.getByRole("columnheader", { name: "Actions" }),
    ).toBeInTheDocument();
  });

  it("adds an SMSC with an AML account", async () => {
    const created = vi.fn((_url: URL, init?: RequestInit) =>
      json(201, { result: { ...smsc, ...JSON.parse(String(init?.body)) } }),
    );
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": (url, init) =>
          init?.method === "POST"
            ? created(url, init)
            : json(200, { result: { items: [] } }),
      }),
    );

    renderWithClient(<SMSCs />, "/");

    fireEvent.click(await screen.findByRole("button", { name: "Add SMSC" }));
    const dialog = await screen.findByRole("dialog");
    const add = within(dialog).getByRole("button", { name: "Add" });

    fireEvent.change(within(dialog).getByLabelText(/^Name/), {
      target: { value: "ella-smsc" },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Addresses/), {
      target: { value: "10.0.0.1:2775, 10.0.0.2:2775" },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Texts system ID/), {
      target: { value: "tcc" },
    });
    fireEvent.click(within(dialog).getByLabelText("The SMSC sends AML"));
    expect(add).toBeDisabled();

    fireEvent.change(within(dialog).getByLabelText(/^AML system ID/), {
      target: { value: "aml" },
    });
    fireEvent.click(add);

    await waitFor(() => expect(created).toHaveBeenCalled());
    expect(JSON.parse(String(created.mock.calls[0][1]?.body))).toEqual({
      name: "ella-smsc",
      enabled: true,
      addresses: ["10.0.0.1:2775", "10.0.0.2:2775"],
      texts: { system_id: "tcc", password: "" },
      aml: { system_id: "aml", password: "" },
      tls: NO_TLS,
    });
  });

  it("refuses an address without a port", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": () => json(200, { result: { items: [] } }),
      }),
    );

    renderWithClient(<SMSCs />, "/");

    fireEvent.click(await screen.findByRole("button", { name: "Add SMSC" }));
    const dialog = await screen.findByRole("dialog");
    const field = within(dialog).getByLabelText(/^Addresses/);
    fireEvent.change(field, { target: { value: "smsc" } });

    expect(field).toHaveAttribute("aria-invalid", "true");
  });
});

describe("SMSC actions", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("disables an SMSC from its row", async () => {
    const put = vi.fn((_url: URL, init?: RequestInit) =>
      json(200, { result: { ...smsc, ...JSON.parse(String(init?.body)) } }),
    );
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/smscs": () => json(200, { result: { items: [smsc] } }),
        "/api/v1/smscs/ella-smsc": (url, init) => put(url, init),
      }),
    );

    renderWithClient(<SMSCs />, "/");

    fireEvent.click(
      await screen.findByRole("button", { name: "Disable ella-smsc" }),
    );

    await waitFor(() => expect(put).toHaveBeenCalled());
    expect(put.mock.calls[0][1]?.method).toBe("PUT");
    expect(JSON.parse(String(put.mock.calls[0][1]?.body))).toMatchObject({
      name: "ella-smsc",
      enabled: false,
      aml: { system_id: "aml", password: "secret" },
    });
    expect(await screen.findByText("ella-smsc disabled")).toBeInTheDocument();
  });
});
