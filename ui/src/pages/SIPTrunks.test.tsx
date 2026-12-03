import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import SIPTrunks from "@/pages/SIPTrunks";
import type { SIPTrunk } from "@/queries/sipTrunks";
import { json, renderWithClient, stubApi } from "@/test/render";

const trunk: SIPTrunk = {
  name: "ella-ims",
  enabled: true,
  inbound_cidrs: ["10.90.3.0/24"],
  callback_uri: "",
  callback_number: "",
  smsc: "",
};

describe("SIP Trunks", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("lists the trunks", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/sip-trunks": () => json(200, { result: { items: [trunk] } }),
      }),
    );

    renderWithClient(<SIPTrunks />, "/");

    const grid = await screen.findByRole("grid");
    expect(await within(grid).findByText("ella-ims")).toBeInTheDocument();
    expect(within(grid).getByText("10.90.3.0/24")).toBeInTheDocument();
    expect(within(grid).getByText("Enabled")).toBeInTheDocument();
  });

  it("adds a trunk", async () => {
    const posted = vi.fn();
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/sip-trunks": (_url, init) => {
          if (init?.method === "POST") {
            posted(JSON.parse(String(init.body)));
            return json(201, { result: trunk });
          }
          return json(200, { result: { items: [] } });
        },
        "/api/v1/smscs": () =>
          json(200, { result: { items: [{ name: "ella-smsc" }] } }),
      }),
    );

    renderWithClient(<SIPTrunks />, "/");

    fireEvent.click(await screen.findByRole("button", { name: "Add" }));
    fireEvent.change(screen.getByRole("textbox", { name: /^Name/ }), {
      target: { value: "ella-ims" },
    });
    fireEvent.change(
      screen.getByRole("textbox", { name: /^Inbound networks/ }),
      {
        target: { value: "10.90.3.0/24, 2001:db8::/32" },
      },
    );
    fireEvent.change(
      screen.getByRole("textbox", { name: /^Callback address/ }),
      { target: { value: "sip:10.90.3.2:5060" } },
    );
    fireEvent.change(
      screen.getByRole("textbox", { name: /^Callback number/ }),
      { target: { value: "+16135550100" } },
    );
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "SMSC" }));
    fireEvent.click(await screen.findByRole("option", { name: "ella-smsc" }));
    fireEvent.click(screen.getByRole("button", { name: "Add" }));

    await waitFor(() =>
      expect(posted).toHaveBeenCalledWith({
        name: "ella-ims",
        enabled: true,
        inbound_cidrs: ["10.90.3.0/24", "2001:db8::/32"],
        callback_uri: "sip:10.90.3.2:5060",
        callback_number: "+16135550100",
        smsc: "ella-smsc",
      }),
    );
  });

  it("refuses an address without a prefix length", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/sip-trunks": () => json(200, { result: { items: [] } }),
      }),
    );

    renderWithClient(<SIPTrunks />, "/");

    fireEvent.click(await screen.findByRole("button", { name: "Add" }));
    fireEvent.change(screen.getByRole("textbox", { name: /^Name/ }), {
      target: { value: "ella-ims" },
    });
    fireEvent.change(
      screen.getByRole("textbox", { name: /^Inbound networks/ }),
      {
        target: { value: "10.90.3.5" },
      },
    );
    expect(screen.getByRole("button", { name: "Add" })).toBeDisabled();
  });
});
