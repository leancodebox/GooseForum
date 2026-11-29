import { useEffect, useState } from "react";

type RenderPreview = (content: string, signal: AbortSignal) => Promise<string>;

export function useMarkdownPreview(content: string, enabled: boolean, render: RenderPreview) {
  const [result, setResult] = useState<{
    content: string;
    render: RenderPreview;
    output: { status: "ready"; html: string } | { status: "error"; error: unknown };
  }>();
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!enabled || !content.trim()) return;
    const request = new AbortController();
    void render(content, request.signal).then(
      html => {
        if (!request.signal.aborted) setResult({ content, render, output: { status: "ready", html } });
      },
      error => {
        if (!request.signal.aborted) setResult({ content, render, output: { status: "error", error } });
      },
    );
    return () => request.abort();
  }, [content, enabled, render, attempt]);

  return {
    result: result?.content === content && result.render === render ? result.output : undefined,
    retry() {
      setResult(undefined);
      setAttempt(current => current + 1);
    },
  };
}
