import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import CallControls from "@/components/CallControls";
import type { Call } from "@/queries/calls";
import { callTakerAuth, json, renderWithClient, stubApi } from "@/test/render";

const ringing: Call = {
  id: 7,
  direction: "in",
  callback_of: null,
  placed_by: null,
  end_code: null,
  trunk: "ims",
  service: "urn:service:sos",
  callback: "+15555550100",
  state: "ringing",
  locations: [],
  answered_by: null,
  answered_at: null,
  created_at: "2026-12-01T10:00:00Z",
  updated_at: "2026-12-01T10:00:00Z",
  ended_at: null,
};

const answered: Call = {
  ...ringing,
  state: "answered",
  answered_by: "taker@example.com",
  answered_at: new Date().toISOString(),
};

class FakePeer {
  static last: FakePeer | null = null;
  iceGatheringState = "complete";
  connectionState = "new";
  localDescription: { sdp: string } | null = null;
  remote: { type: string; sdp: string } | null = null;
  closed = false;
  tracks = 0;
  onconnectionstatechange: (() => void) | null = null;
  ontrack: (() => void) | null = null;

  constructor() {
    FakePeer.last = this;
  }

  addTrack() {
    this.tracks++;
  }

  createOffer() {
    return Promise.resolve({ type: "offer", sdp: "v=0 browser offer" });
  }

  setLocalDescription(d: { sdp: string }) {
    this.localDescription = d;
    return Promise.resolve();
  }

  setRemoteDescription(d: { type: string; sdp: string }) {
    this.remote = d;
    this.connectionState = "connected";
    this.onconnectionstatechange?.();
    return Promise.resolve();
  }

  addEventListener() {}

  removeEventListener() {}

  close() {
    this.closed = true;
  }
}

const track = { enabled: true, stop: vi.fn() };

function stubMedia(
  getUserMedia = vi.fn().mockResolvedValue({
    getTracks: () => [track],
    getAudioTracks: () => [track],
  }),
) {
  vi.stubGlobal("RTCPeerConnection", FakePeer);
  vi.stubGlobal("navigator", { ...navigator, mediaDevices: { getUserMedia } });
  return getUserMedia;
}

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
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("shows nothing for an abandoned call without a number", () => {
    renderWithClient(
      <CallControls call={{ ...ringing, state: "abandoned", callback: "" }} />,
      "/",
      callTakerAuth,
    );

    expect(screen.queryByLabelText("Call controls")).not.toBeInTheDocument();
  });

  it("calls the caller back and opens the callback", async () => {
    stubMedia();
    const placed = vi.fn(() =>
      json(201, { result: { id: 9, sdp: "v=0 psap answer" } }),
    );
    vi.stubGlobal(
      "fetch",
      stubApi({
        "/api/v1/calls/7/callback": (_, init) => {
          expect(JSON.parse(String(init?.body))).toEqual({
            sdp: "v=0 browser offer",
          });
          return placed();
        },
      }),
    );

    renderWithClient(
      <Routes>
        <Route
          path="/calls/7"
          element={<CallControls call={{ ...ringing, state: "abandoned" }} />}
        />
        <Route path="/calls/9" element={<p>Callback page</p>} />
      </Routes>,
      "/calls/7",
      callTakerAuth,
    );

    fireEvent.click(screen.getByRole("button", { name: "Call back" }));

    expect(await screen.findByText("Callback page")).toBeInTheDocument();
    expect(placed).toHaveBeenCalled();
    expect(FakePeer.last?.remote).toEqual({
      type: "answer",
      sdp: "v=0 psap answer",
    });
  });

  it("offers no callback without a number to call", () => {
    renderWithClient(
      <CallControls
        call={{
          ...ringing,
          state: "ended",
          callback: "sip:ue@ims.example.com",
        }}
      />,
      "/",
      callTakerAuth,
    );

    expect(
      screen.queryByRole("button", { name: "Call back" }),
    ).not.toBeInTheDocument();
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
          callback_of: 7,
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
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});
