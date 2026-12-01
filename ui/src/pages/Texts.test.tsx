import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import ConversationPage from "@/pages/Conversation";
import Texts from "@/pages/Texts";
import type { Conversation, Text } from "@/queries/texts";
import { json, renderWithClient, stubApi } from "@/test/render";

const received: Text = {
  id: 1,
  direction: "in",
  msisdn: "15550001",
  number: "911",
  smsc: "ella-smsc",
  encoding: "gsm7",
  text: "help",
  status: "received",
  error: "",
  parts: [],
  created_at: "2026-12-01T12:00:00Z",
  updated_at: "2026-12-01T12:00:00Z",
};

const sent: Text = {
  ...received,
  id: 2,
  direction: "out",
  text: "on our way",
  status: "delivered",
  parts: [{ part: 1, message_id: "42", status: "delivered", error: "" }],
};

const conversation: Conversation = {
  msisdn: "15550001",
  number: "911",
  smsc: "ella-smsc",
  texts: 2,
  last: {
    id: 2,
    direction: "out",
    text: "on our way",
    status: "delivered",
    created_at: "2026-12-01T12:01:00Z",
  },
};

const routes = (post?: (url: URL, init?: RequestInit) => Response) => ({
  "/api/v1/texts/conversations": () =>
    json(200, { result: { items: [conversation] } }),
  "/api/v1/texts/retention": () => json(200, { result: { max_age_days: 7 } }),
  "/api/v1/texts": (url: URL, init?: RequestInit) =>
    init?.method === "POST" && post
      ? post(url, init)
      : json(200, { result: { items: [received, sent] } }),
});

const renderConversation = () =>
  renderWithClient(
    <Routes>
      <Route path="/texts/:msisdn" element={<ConversationPage />} />
    </Routes>,
    "/texts/15550001",
  );

describe("Texts", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("lists the conversations", async () => {
    vi.stubGlobal("fetch", stubApi(routes()));

    renderWithClient(<Texts />, "/");

    expect(
      await screen.findByRole("link", { name: "15550001" }),
    ).toHaveAttribute("href", "/texts/15550001");
    expect(screen.getByText("You: on our way")).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Phone" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("7")).toBeInTheDocument();
  });

  it("shows an empty table", async () => {
    vi.stubGlobal(
      "fetch",
      stubApi({
        ...routes(),
        "/api/v1/texts/conversations": () =>
          json(200, { result: { items: [] } }),
      }),
    );

    renderWithClient(<Texts />, "/");

    expect(await screen.findByText("No rows")).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Last text" }),
    ).toBeInTheDocument();
  });

  it("starts a new text", async () => {
    const post = vi.fn((_url: URL, init?: RequestInit) =>
      json(201, {
        result: {
          ...sent,
          ...JSON.parse(String(init?.body)),
          msisdn: "15550009",
        },
      }),
    );
    vi.stubGlobal("fetch", stubApi(routes(post)));

    renderWithClient(<Texts />, "/");

    fireEvent.click(await screen.findByRole("button", { name: "New text" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText(/^To/), {
      target: { value: "15550009" },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Text/), {
      target: { value: "Are you safe?" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));

    await waitFor(() => expect(post).toHaveBeenCalled());
    expect(JSON.parse(String(post.mock.calls[0][1]?.body))).toEqual({
      to: "15550009",
      from: "911",
      text: "Are you safe?",
    });
  });
});

describe("Conversation", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows the thread", async () => {
    vi.stubGlobal("fetch", stubApi(routes()));

    renderConversation();

    expect(
      await screen.findByRole("heading", { name: "Texts / 15550001" }),
    ).toBeInTheDocument();
    const log = await screen.findByRole("log", { name: "Messages" });
    expect(await within(log).findByText("help")).toBeInTheDocument();
    expect(within(log).getByText(/Delivered/)).toBeInTheDocument();
    expect(
      screen.getByText("Texted 911 through ella-smsc"),
    ).toBeInTheDocument();
  });

  it("replies to the phone", async () => {
    const post = vi.fn((_url: URL, init?: RequestInit) =>
      json(201, { result: { ...sent, ...JSON.parse(String(init?.body)) } }),
    );
    vi.stubGlobal("fetch", stubApi(routes(post)));

    renderConversation();

    const field = await screen.findByLabelText("Reply");
    fireEvent.change(field, { target: { value: "stay on the line" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => expect(post).toHaveBeenCalled());
    expect(JSON.parse(String(post.mock.calls[0][1]?.body))).toEqual({
      to: "15550001",
      text: "stay on the line",
    });
    await waitFor(() => expect(field).toHaveValue(""));
  });
});
