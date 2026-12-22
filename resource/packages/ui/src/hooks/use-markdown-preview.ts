import { useEffect, useEffectEvent, useState } from "react";

export function useMarkdownPreview(key: string, render: (signal: AbortSignal) => Promise<string>, delay = 0) {
  const [result, setResult] = useState<{
    key: string;
    output: { status: "ready"; html: string } | { status: "error"; error: unknown };
  }>();
  // Submit the latest draft, but only restart the debounce for a new preview key.
  const requestPreview = useEffectEvent(render);
  const current = key && result?.key === key ? result.output : undefined;
  useEffect(() => {
    if (!key || current) return;
    const request = new AbortController();
    const load = () => void requestPreview(request.signal).then(
      html => {
        if (!request.signal.aborted) setResult({ key, output: { status: "ready", html } });
      },
      error => {
        if (!request.signal.aborted) setResult({ key, output: { status: "error", error } });
      },
    );
    const timer = delay ? window.setTimeout(load, delay) : undefined;
    if (!delay) load();
    return () => {
      window.clearTimeout(timer);
      request.abort();
    };
  }, [key, current, delay]);

  return { result: current, retry: () => setResult(undefined) };
}
