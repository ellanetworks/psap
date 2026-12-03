import { useCallback, useEffect, useRef, useState } from "react";

export interface DesktopAlert {
  key: string;
  title: string;
  body: string;
  onClick: () => void;
}

const supported = () =>
  typeof window !== "undefined" && "Notification" in window;

export function useNotificationPermission() {
  const [permission, setPermission] = useState<
    NotificationPermission | "unsupported"
  >(() => (supported() ? Notification.permission : "unsupported"));

  const request = useCallback(async () => {
    if (!supported()) return;
    setPermission(await Notification.requestPermission());
  }, []);

  return { permission, request };
}

export function useDesktopNotifications(alerts: DesktopAlert[]) {
  const shown = useRef(new Map<string, Notification>());

  useEffect(() => {
    if (!supported() || Notification.permission !== "granted") return;
    const keys = new Set(alerts.map((a) => a.key));
    for (const [key, n] of shown.current) {
      if (!keys.has(key)) {
        n.close();
        shown.current.delete(key);
      }
    }
    for (const a of alerts) {
      if (shown.current.has(a.key)) continue;
      const n = new Notification(a.title, {
        body: a.body,
        tag: a.key,
        requireInteraction: true,
      });
      n.onclick = () => {
        window.focus();
        a.onClick();
        n.close();
      };
      shown.current.set(a.key, n);
    }
  }, [alerts]);

  useEffect(() => {
    const open = shown.current;
    return () => {
      for (const n of open.values()) n.close();
      open.clear();
    };
  }, []);
}
