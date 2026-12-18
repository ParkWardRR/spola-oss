export type SSEEvent = {
  type: "click" | "health" | "link" | "audit";
  data: any;
};

export type SSEListener = (event: SSEEvent) => void;

export function connectSSE(
  onEvent: SSEListener,
  onStatus: (connected: boolean) => void,
): () => void {
  const es = new EventSource("/api/v1/events");

  es.onopen = () => onStatus(true);

  es.onerror = () => onStatus(false);

  es.onmessage = (msg) => {
    try {
      const parsed = JSON.parse(msg.data) as SSEEvent;
      onEvent(parsed);
    } catch {}
  };

  for (const type of ["click", "health", "link", "audit"] as const) {
    es.addEventListener(type, (msg: MessageEvent) => {
      try {
        const data = JSON.parse(msg.data);
        onEvent({ type, data });
      } catch {}
    });
  }

  return () => es.close();
}
