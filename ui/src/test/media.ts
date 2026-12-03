import { vi } from "vitest";

export class FakePeer {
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

  async createOffer() {
    await new Promise((r) => setTimeout(r, 0));
    if (this.closed) return new Promise<never>(() => undefined);
    return { type: "offer", sdp: "v=0 browser offer" };
  }

  async setLocalDescription(d: { sdp: string }) {
    await new Promise((r) => setTimeout(r, 0));
    if (this.closed) return new Promise<never>(() => undefined);
    this.localDescription = d;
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

export const track = { enabled: true, stop: vi.fn() };

export function stubMedia(
  getUserMedia = vi.fn().mockResolvedValue({
    getTracks: () => [track],
    getAudioTracks: () => [track],
  }),
) {
  vi.stubGlobal("RTCPeerConnection", FakePeer);
  vi.stubGlobal("navigator", { ...navigator, mediaDevices: { getUserMedia } });
  return getUserMedia;
}
