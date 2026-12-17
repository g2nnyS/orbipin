import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { wsUrl, type WsMessage } from "./api";
import { DEMO_MODE, subscribeDemoRealtime } from "./mock";

type Listener = (msg: WsMessage) => void;

interface RealtimeValue {
  connected: boolean;
  subscribe: (fn: Listener) => () => void;
}

const RealtimeContext = createContext<RealtimeValue | null>(null);

export function RealtimeProvider({ token, children }: { token: string; children: ReactNode }) {
  const [connected, setConnected] = useState(false);
  const listeners = useRef(new Set<Listener>());

  useEffect(() => {
    if (!token) {
      setConnected(false);
      return;
    }
    if (DEMO_MODE) {
      setConnected(true);
      const push = (msg: WsMessage) => listeners.current.forEach((fn) => fn(msg));
      push({ type: "hello", serverTime: new Date().toISOString() });
      const unsubscribe = subscribeDemoRealtime(push);
      return () => {
        unsubscribe();
        setConnected(false);
      };
    }
    let ws: WebSocket | null = null;
    let closed = false;
    let retry = 0;
    let timer: number | undefined;

    const connect = () => {
      if (closed) return;
      try {
        ws = new WebSocket(wsUrl(token));
      } catch {
        schedule();
        return;
      }
      ws.onopen = () => {
        retry = 0;
        setConnected(true);
      };
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data) as WsMessage;
          listeners.current.forEach((fn) => fn(msg));
        } catch {
          // Ignore malformed frames.
        }
      };
      ws.onclose = () => {
        setConnected(false);
        ws = null;
        schedule();
      };
      ws.onerror = () => {
        ws?.close();
      };
    };

    const schedule = () => {
      if (closed) return;
      const delay = Math.min(5000, 800 * 2 ** retry);
      retry += 1;
      timer = window.setTimeout(connect, delay);
    };

    connect();
    return () => {
      closed = true;
      if (timer) window.clearTimeout(timer);
      if (ws) {
        ws.onclose = null;
        ws.close();
      }
      setConnected(false);
    };
  }, [token]);

  const subscribe = useCallback((fn: Listener) => {
    listeners.current.add(fn);
    return () => {
      listeners.current.delete(fn);
    };
  }, []);

  const value = useMemo(() => ({ connected, subscribe }), [connected, subscribe]);
  return <RealtimeContext.Provider value={value}>{children}</RealtimeContext.Provider>;
}

export function useRealtime(handler: Listener) {
  const ctx = useContext(RealtimeContext);
  const ref = useRef(handler);
  ref.current = handler;
  useEffect(() => {
    if (!ctx) return;
    return ctx.subscribe((msg) => ref.current(msg));
  }, [ctx]);
  return ctx?.connected ?? false;
}

export function useConnected() {
  return useContext(RealtimeContext)?.connected ?? false;
}
