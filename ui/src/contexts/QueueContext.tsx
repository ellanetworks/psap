import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@/contexts/AuthContext";
import { getQueue, type Queue } from "@/queries/queue";

export const QUEUE_WAIT_SECONDS = 25;
export const LOST_AFTER_MS = 10_000;
const BACKOFF_MS = [1000, 2000, 5000];

export interface QueueState {
  enabled: boolean;
  queue: Queue | null;
  connected: boolean;
  offset: number;
}

const disabled: QueueState = {
  enabled: false,
  queue: null,
  connected: true,
  offset: 0,
};

const QueueContext = createContext<QueueState>(disabled);

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

export function QueueProvider({ children }: { children: ReactNode }) {
  const enabled = useAuth().can("incidents:handle");
  const client = useQueryClient();
  const [state, setState] = useState<QueueState>({
    ...disabled,
    enabled,
  });

  useEffect(() => {
    if (!enabled) return;
    const loop = { stopped: false };

    const run = async () => {
      let version: number | undefined;
      let failingSince: number | null = null;
      let failures = 0;
      while (!loop.stopped) {
        try {
          const q = await getQueue(
            version,
            version === undefined ? undefined : QUEUE_WAIT_SECONDS,
          );
          if (loop.stopped) return;
          const changed = q.version !== version;
          version = q.version;
          failingSince = null;
          failures = 0;
          setState({
            enabled: true,
            queue: q,
            connected: true,
            offset: Date.parse(q.now) - Date.now(),
          });
          if (changed) {
            void client.invalidateQueries({ queryKey: ["incidents"] });
            void client.invalidateQueries({ queryKey: ["calls"] });
            void client.invalidateQueries({ queryKey: ["call-takers"] });
          }
        } catch {
          if (loop.stopped) return;
          failingSince ??= Date.now();
          if (Date.now() - failingSince >= LOST_AFTER_MS) {
            setState((s) => ({ ...s, connected: false }));
          }
          await sleep(BACKOFF_MS[Math.min(failures, BACKOFF_MS.length - 1)]);
          failures++;
          version = undefined;
        }
      }
    };

    void run();
    return () => {
      loop.stopped = true;
    };
  }, [enabled, client]);

  return (
    <QueueContext.Provider value={enabled ? state : disabled}>
      {children}
    </QueueContext.Provider>
  );
}

export const useQueue = () => useContext(QueueContext);

export function waitedSeconds(since: string, offset: number, now: number) {
  return Math.max(0, Math.floor((now + offset - Date.parse(since)) / 1000));
}

export function formatWait(seconds: number) {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

export function useNow(active: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const tick = () => setNow(Date.now());
    const first = setTimeout(tick, 0);
    const t = setInterval(tick, 1000);
    return () => {
      clearTimeout(first);
      clearInterval(t);
    };
  }, [active]);
  return now;
}
