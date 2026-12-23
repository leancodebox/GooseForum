import { useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";

const maxRatio = 0.85;
const snapRatio = 0.95;

function readRatio(key: string, fallback: number) {
  try {
    const value = Number(localStorage.getItem(key));
    if (value > 0 && value <= maxRatio) return value;
  } catch {
    // Storage may be unavailable in private browsing.
  }
  return fallback;
}

export function useComposerSize(publishing: boolean, visible: boolean, expanded: boolean, toggle: () => void) {
  const key = publishing ? "goose:composer:topic-height" : "goose:composer:reply-height";
  const initial = publishing ? 0.65 : 0.48;
  const [ratio, setRatio] = useState(() => readRatio(key, initial));
  const [viewport, setViewport] = useState(() => window.innerHeight);
  const drag = useRef<{ id: number; startY: number; height: number; ratio: number } | null>(null);
  const min = Math.min(publishing ? 360 : 300, Math.floor(viewport * maxRatio));
  const max = Math.floor(viewport * maxRatio);
  const clamp = (pixels: number) => Math.min(max, Math.max(min, Math.round(pixels)));
  const height = clamp(ratio * viewport);

  useLayoutEffect(() => {
    if (!visible) return;
    const resize = () => setViewport(window.innerHeight);
    resize();
    window.addEventListener("resize", resize);
    return () => {
      drag.current = null;
      window.removeEventListener("resize", resize);
    };
  }, [visible]);

  function remember(next: number) {
    setRatio(next);
    try {
      localStorage.setItem(key, String(next));
    } catch {
      // The current window still uses the new height.
    }
  }

  function move(event: PointerEvent<HTMLDivElement>, finish: boolean) {
    const start = drag.current;
    if (!start || event.pointerId !== start.id) return;
    const delta = start.startY - event.clientY;
    const pixels = start.height + delta;
    if (finish) drag.current = null;
    if (Math.abs(delta) < 3) {
      setRatio(start.ratio);
    } else if (finish && pixels >= viewport * snapRatio) {
      // Maximizing should not overwrite the size to restore to.
      setRatio(start.ratio);
      toggle();
    } else if (finish) {
      remember(clamp(pixels) / viewport);
    } else {
      setRatio(clamp(pixels) / viewport);
    }
  }

  function keyDown(event: KeyboardEvent<HTMLDivElement>) {
    const step = event.shiftKey ? 80 : 24;
    switch (event.key) {
      case "ArrowUp": remember(clamp(height + step) / viewport); break;
      case "ArrowDown": remember(clamp(height - step) / viewport); break;
      case "Home": remember(min / viewport); break;
      case "End": remember(max / viewport); break;
      case "Enter": toggle(); break;
      default: return;
    }
    event.preventDefault();
  }

  return {
    height,
    handle: {
      "aria-valuenow": height,
      "aria-valuemin": min,
      "aria-valuemax": max,
      onKeyDown: keyDown,
      onDoubleClick: () => remember(initial),
      onPointerDown(event: PointerEvent<HTMLDivElement>) {
        if (expanded || !event.isPrimary || event.button !== 0) return;
        event.preventDefault();
        event.currentTarget.setPointerCapture(event.pointerId);
        drag.current = { id: event.pointerId, startY: event.clientY, height, ratio };
      },
      onPointerMove: (event: PointerEvent<HTMLDivElement>) => move(event, false),
      onPointerUp: (event: PointerEvent<HTMLDivElement>) => move(event, true),
      onLostPointerCapture(event: PointerEvent<HTMLDivElement>) {
        if (drag.current?.id !== event.pointerId) return;
        setRatio(drag.current.ratio);
        drag.current = null;
      },
    },
  };
}
