let nextId = 0;

interface Toast {
  id: number;
  message: string;
  type: "success" | "error";
}

export const toasts = $state<Toast[]>([]);

export function notify(message: string, type: "success" | "error" = "success") {
  const id = nextId++;
  toasts.push({ id, message, type });
  setTimeout(() => {
    const idx = toasts.findIndex((t) => t.id === id);
    if (idx !== -1) toasts.splice(idx, 1);
  }, 4000);
}

export async function attempt<T = unknown>(
  fn: () => Promise<T>,
  successMsg: string,
): Promise<T | null> {
  try {
    const result = await fn();
    notify(successMsg, "success");
    return result;
  } catch (err) {
    notify(err instanceof Error ? err.message : String(err), "error");
    return null;
  }
}
