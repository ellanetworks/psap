import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { answerCall, hangUpCall } from "@/queries/calls";

export type VoiceStatus = "connecting" | "connected" | "lost";

export interface Voice {
  callId: number | null;
  status: VoiceStatus | null;
  muted: boolean;
  answer: (callId: number) => Promise<void>;
  hangUp: () => Promise<void>;
  release: () => void;
  toggleMute: () => void;
}

const VoiceContext = createContext<Voice | null>(null);

const GATHER_TIMEOUT_MS = 3000;

export class MicrophoneError extends Error {
  constructor() {
    super(
      "The browser gives no access to a microphone. It needs HTTPS, or localhost, and the permission to use the microphone.",
    );
    this.name = "MicrophoneError";
  }
}

function gathered(pc: RTCPeerConnection): Promise<void> {
  if (pc.iceGatheringState === "complete") return Promise.resolve();
  return new Promise((resolve) => {
    const done = () => {
      pc.removeEventListener("icegatheringstatechange", check);
      clearTimeout(timer);
      resolve();
    };
    const check = () => {
      if (pc.iceGatheringState === "complete") done();
    };
    const timer = setTimeout(done, GATHER_TIMEOUT_MS);
    pc.addEventListener("icegatheringstatechange", check);
  });
}

async function microphone(): Promise<MediaStream> {
  if (!navigator.mediaDevices?.getUserMedia) throw new MicrophoneError();
  try {
    return await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: true, noiseSuppression: true },
    });
  } catch {
    throw new MicrophoneError();
  }
}

interface Connection {
  callId: number;
  pc: RTCPeerConnection;
  stream: MediaStream;
}

export function VoiceProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const audio = useRef<HTMLAudioElement | null>(null);
  const conn = useRef<Connection | null>(null);
  const [callId, setCallId] = useState<number | null>(null);
  const [status, setStatus] = useState<VoiceStatus | null>(null);
  const [muted, setMuted] = useState(false);

  const release = useCallback(() => {
    const c = conn.current;
    conn.current = null;
    if (c) {
      c.pc.close();
      c.stream.getTracks().forEach((t) => t.stop());
    }
    if (audio.current) audio.current.srcObject = null;
    setCallId(null);
    setStatus(null);
    setMuted(false);
  }, []);

  useEffect(() => {
    audio.current = new Audio();
    audio.current.autoplay = true;
    return release;
  }, [release]);

  const answer = useCallback(
    async (id: number) => {
      release();
      const stream = await microphone();
      const pc = new RTCPeerConnection();
      conn.current = { callId: id, pc, stream };
      setCallId(id);
      setStatus("connecting");

      stream.getTracks().forEach((t) => pc.addTrack(t, stream));
      pc.ontrack = (e) => {
        if (audio.current) {
          audio.current.srcObject = e.streams[0] ?? new MediaStream([e.track]);
          void audio.current.play().catch(() => undefined);
        }
      };
      pc.onconnectionstatechange = () => {
        if (conn.current?.pc !== pc) return;
        if (pc.connectionState === "connected") setStatus("connected");
        if (pc.connectionState === "failed") setStatus("lost");
      };

      try {
        await pc.setLocalDescription(await pc.createOffer());
        await gathered(pc);
        const sdp = await answerCall(id, pc.localDescription?.sdp ?? "");
        if (conn.current?.pc !== pc) return;
        await pc.setRemoteDescription({ type: "answer", sdp });
      } catch (err) {
        if (conn.current?.pc === pc) release();
        throw err;
      } finally {
        void queryClient.invalidateQueries({ queryKey: ["calls"] });
      }
    },
    [queryClient, release],
  );

  const hangUp = useCallback(async () => {
    const id = conn.current?.callId ?? callId;
    if (id === null) return;
    try {
      await hangUpCall(id);
    } finally {
      release();
      void queryClient.invalidateQueries({ queryKey: ["calls"] });
    }
  }, [callId, queryClient, release]);

  const toggleMute = useCallback(() => {
    const c = conn.current;
    if (!c) return;
    const next = !muted;
    c.stream.getAudioTracks().forEach((t) => (t.enabled = !next));
    setMuted(next);
  }, [muted]);

  const value = useMemo(
    () => ({ callId, status, muted, answer, hangUp, release, toggleMute }),
    [callId, status, muted, answer, hangUp, release, toggleMute],
  );

  return (
    <VoiceContext.Provider value={value}>{children}</VoiceContext.Provider>
  );
}

export function useVoice(): Voice {
  const v = useContext(VoiceContext);
  if (!v) throw new Error("useVoice must be used within a VoiceProvider");
  return v;
}
