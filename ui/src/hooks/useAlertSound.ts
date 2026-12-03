import { useCallback, useEffect, useState } from "react";

export type Tone = "ring" | "chime" | "urgent" | "soft";

interface Pattern {
  period: number;
  gain: number;
  notes: { at: number; length: number; hz: number[] }[];
}

const PATTERNS: Record<Tone, Pattern> = {
  ring: {
    period: 4,
    gain: 0.25,
    notes: [
      { at: 0, length: 0.4, hz: [440, 480] },
      { at: 0.6, length: 0.4, hz: [440, 480] },
    ],
  },
  chime: {
    period: 10,
    gain: 0.25,
    notes: [
      { at: 0, length: 0.25, hz: [660] },
      { at: 0.3, length: 0.45, hz: [880] },
    ],
  },
  urgent: {
    period: 1,
    gain: 0.3,
    notes: [
      { at: 0, length: 0.2, hz: [960] },
      { at: 0.25, length: 0.2, hz: [770] },
      { at: 0.5, length: 0.2, hz: [960] },
      { at: 0.75, length: 0.2, hz: [770] },
    ],
  },
  soft: {
    period: 10,
    gain: 0.08,
    notes: [{ at: 0, length: 0.15, hz: [880] }],
  },
};

const RAMP = 0.01;

let shared: AudioContext | null = null;
const buffers = new Map<Tone, AudioBuffer>();

function audio(): AudioContext | null {
  if (shared) return shared;
  if (typeof window === "undefined" || !("AudioContext" in window)) return null;
  shared = new AudioContext();
  return shared;
}

function render(ctx: AudioContext, tone: Tone): AudioBuffer {
  const cached = buffers.get(tone);
  if (cached) return cached;
  const p = PATTERNS[tone];
  const rate = ctx.sampleRate;
  const buffer = ctx.createBuffer(1, Math.round(p.period * rate), rate);
  const data = buffer.getChannelData(0);
  for (const n of p.notes) {
    const start = Math.round(n.at * rate);
    const length = Math.round(n.length * rate);
    for (let i = 0; i < length && start + i < data.length; i++) {
      const t = i / rate;
      const envelope = Math.min(1, t / RAMP, (n.length - t) / RAMP);
      let v = 0;
      for (const hz of n.hz) v += Math.sin(2 * Math.PI * hz * t);
      data[start + i] += (v / n.hz.length) * p.gain * envelope;
    }
  }
  buffers.set(tone, buffer);
  return buffer;
}

export function useAlertSound(tone: Tone | null) {
  const [ctx] = useState(audio);
  const [running, setRunning] = useState(() => ctx?.state === "running");

  useEffect(() => {
    if (!ctx) return;
    const update = () => setRunning(ctx.state === "running");
    const unlock = () => void ctx.resume().then(update, update);
    ctx.addEventListener("statechange", update);
    window.addEventListener("pointerdown", unlock);
    window.addEventListener("keydown", unlock);
    unlock();
    return () => {
      ctx.removeEventListener("statechange", update);
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
    };
  }, [ctx]);

  useEffect(() => {
    if (!ctx || !tone) return;
    const source = ctx.createBufferSource();
    source.buffer = render(ctx, tone);
    source.loop = true;
    source.connect(ctx.destination);
    source.start();
    return () => {
      source.stop();
      source.disconnect();
    };
  }, [ctx, tone]);

  const test = useCallback(() => {
    if (!ctx) return;
    void ctx.resume();
    const source = ctx.createBufferSource();
    source.buffer = render(ctx, "ring");
    source.connect(ctx.destination);
    source.start();
  }, [ctx]);

  return { supported: ctx !== null, blocked: ctx !== null && !running, test };
}
