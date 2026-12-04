import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import CallControls from "@/components/CallControls";
import type { Call } from "@/queries/calls";
import { FakePeer, stubMedia, track } from "@/test/media";
import { callTakerAuth, json, renderWithClient, stubApi } from "@/test/render";

const ringing: Call = {
  id: 7,
  incident_id:
    "urn:emergency:uid:incidentid:01KBN3W2D0ABCDEFGHJKMNPQRS:psap.example.org",
  direction: "in",
  placed_by: null,
  end_code: null,
  trunk: "ims",
  service: "urn:service:sos",
  callback_of: null,
  number: "+15555550100",
  state: "ringing",
  locations: [],
  answered_by: null,
  answered_at: null,
  created_at: "2026-12-01T10:00:00Z",
  updated_at: "2026-12-01T10:00:00Z",
  ended_at: null,
  cut_off_by: null,
  cut_off_at: null,
};

const answered: Call = {
  ...ringing,
  state: "answered",
  answered_by: "taker@example.com",
  answered_at: new Date().toISOString(),
};

function Harness() {
  const [call, setCall] = useState(ringing);
  return (
    <>
      <CallControls call={call} />
      <button type="button" onClick={() => setCall(answered)}>
        Refetch
      </button>
    </>
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  FakePeer.last = null;
  track.enabled = true;
});

describe("CallControls", () => {
  it("answers a ringing call with the microphone", async () => {
    stubMedia();
    const answer = vi.fn(() =>
      json(200, { result: { sdp: "v=0 psap answer" } }),
    );
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls/7/answer": (_, init) => {
          expect(JSON.parse(String(init?.body))).toEqual({
            sdp: "v=0 browser offer",
          });
          return answer();
        },
      }),
    );

    renderWithClient(<Harness />, "/", callTakerAuth);

    fireEvent.click(screen.getByRole("button", { name: "Answer" }));

    await waitFor(() => expect(answer).toHaveBeenCalled());
    await waitFor(() =>
      expect(FakePeer.last?.remote).toEqual({
        type: "answer",
        sdp: "v=0 psap answer",
      }),
    );
    expect(FakePeer.last?.tracks).toBe(1);

    fireEvent.click(screen.getByRole("button", { name: "Refetch" }));

    expect(await screen.findByText(/^Connected/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Mute" }));
    expect(track.enabled).toBe(false);
    expect(screen.getByRole("button", { name: "Unmute" })).toBeInTheDocument();
  });

  it("says when the browser has no microphone", async () => {
    stubMedia(vi.fn().mockRejectedValue(new Error("NotAllowedError")));
    const answer = vi.fn(() => json(200, { result: { sdp: "v=0" } }));
    vi.stubGlobal("fetch", stubApi({ "/api/v1/calls/7/answer": answer }));

    renderWithClient(<CallControls call={ringing} />, "/", callTakerAuth);

    fireEvent.click(screen.getByRole("button", { name: "Answer" }));

    expect(
      await screen.findByText(/gives no access to a microphone/),
    ).toBeInTheDocument();
    expect(answer).not.toHaveBeenCalled();
  });

  it("shows the conflict when another call taker answered first", async () => {
    stubMedia();
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls/7/answer": () =>
          json(409, { error: "Another call taker answered the call" }),
      }),
    );

    renderWithClient(<CallControls call={ringing} />, "/", callTakerAuth);

    fireEvent.click(screen.getByRole("button", { name: "Answer" }));

    expect(
      await screen.findByText("Another call taker answered the call"),
    ).toBeInTheDocument();
    expect(FakePeer.last?.closed).toBe(true);
  });

  it("offers to reconnect and hang up an answered call without audio", async () => {
    stubMedia();
    const hangup = vi.fn(() => new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", stubApi({ "/api/v1/calls/7/hangup": hangup }));

    renderWithClient(<CallControls call={answered} />, "/", callTakerAuth);

    expect(
      screen.getByText(/with no audio in this browser/),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Reconnect" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Hang up" }));

    await waitFor(() => expect(hangup).toHaveBeenCalled());
  });

  it("names the call taker who answered", () => {
    renderWithClient(
      <CallControls call={{ ...answered, answered_by: "other@example.com" }} />,
      "/",
      callTakerAuth,
    );

    expect(
      screen.getByText(/Answered by other@example.com/),
    ).toBeInTheDocument();
    for (const b of screen.getAllByRole("button")) expect(b).toBeDisabled();
  });

  it("keeps its buttons in place, disabled, without a call", () => {
    renderWithClient(<CallControls />, "/", callTakerAuth);

    const buttons = screen.getAllByRole("button");
    expect(buttons.map((b) => b.textContent)).toEqual([
      "Call back",
      "Mute",
      "Hang up",
    ]);
    for (const b of buttons) expect(b).toBeDisabled();
  });

  it("keeps the same slots while a call rings", () => {
    renderWithClient(<CallControls call={ringing} />, "/", callTakerAuth);

    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Answer",
      "Mute",
      "Hang up",
    ]);
    expect(screen.getByText("Ringing")).toBeInTheDocument();
  });

  it("lets the call taker hang up a callback that rings", async () => {
    stubMedia();
    const hangup = vi.fn(() => new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", stubApi({ "/api/v1/calls/9/hangup": hangup }));

    renderWithClient(
      <CallControls
        call={{
          ...ringing,
          id: 9,
          direction: "out",
          state: "calling",
          placed_by: "taker@example.com",
        }}
      />,
      "/",
      callTakerAuth,
    );

    fireEvent.click(screen.getByRole("button", { name: "Hang up" }));

    await waitFor(() => expect(hangup).toHaveBeenCalled());
  });

  it("names the call taker who placed a callback", () => {
    renderWithClient(
      <CallControls
        call={{
          ...ringing,
          id: 9,
          direction: "out",
          state: "calling",
          placed_by: "other@example.com",
        }}
      />,
      "/",
      callTakerAuth,
    );

    expect(
      screen.getByText(/Called back by other@example.com/),
    ).toBeInTheDocument();
    for (const b of screen.getAllByRole("button")) expect(b).toBeDisabled();
  });
});
