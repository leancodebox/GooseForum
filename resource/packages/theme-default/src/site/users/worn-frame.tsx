import { useEffect, useLayoutEffect, useState } from "react";
import type { FrameDisplay } from "@gooseforum/client";
import { useGooseRuntime } from "@gooseforum/runtime";
import { AvatarFrameImage } from "@gooseforum/ui/components/avatar-frame";

type Load = (ids: number[]) => Promise<FrameDisplay[]>;
type Listener = (item?: FrameDisplay) => void;
const listeners = new Map<number, Set<Listener>>();
const pending = new Set<number>();
const versions = new Map<number, symbol>();

// A recent positive result can paint immediately while the server revalidates it.
const cacheKey = "goose:worn-frames:v1";
const maxFrames = 128;
const cacheTTL = 60_000;
type CachedFrame = FrameDisplay & { expiresAt: string };
const recent = new Map<number, CachedFrame>();
const builtin = /^\/static\/frames\/(?:motion\/)?[\w-]+\.(?:svg|webp)$/;

try {
  const saved: CachedFrame[] = JSON.parse(sessionStorage.getItem(cacheKey) ?? "[]");
  for (const frame of saved.slice(-maxFrames)) {
    if (Date.parse(frame.expiresAt) > Date.now() && typeof frame.url === "string" && builtin.test(frame.url))
      recent.set(frame.userId, frame);
  }
} catch {
  // Session storage may be unavailable.
}

let saving = false;
function remember(id: number, frame?: FrameDisplay) {
  const removed = recent.delete(id);
  if (!frame && !removed) return;
  if (frame) {
    const limit = Date.now() + cacheTTL;
    const until = frame.expiresAt ? Math.min(limit, Date.parse(frame.expiresAt)) : limit;
    // Only the provisional copy times out if revalidation stalls or fails.
    if (until > Date.now()) recent.set(id, { ...frame, expiresAt: new Date(until).toISOString() });
    const oldest = recent.keys().next().value;
    if (recent.size > maxFrames && oldest !== undefined) recent.delete(oldest);
  }
  if (saving) return;
  saving = true;
  queueMicrotask(() => {
    saving = false;
    try {
      const saved = [...recent.values()].filter((frame) => builtin.test(frame.url));
      sessionStorage.setItem(cacheKey, JSON.stringify(saved));
    } catch {
      // The in-memory cache still works.
    }
  });
}

function cached(id: number) {
  const entry = recent.get(id);
  return entry && Date.parse(entry.expiresAt) > Date.now() ? entry : undefined;
}

export function updateFrame(id: number, frame?: FrameDisplay) {
  versions.delete(id);
  if (frame?.expiresAt && Date.parse(frame.expiresAt) <= Date.now()) frame = undefined;
  remember(id, frame);
  listeners.get(id)?.forEach((fn) => fn(frame));
}

// Collect visible avatars across components in the same render, including repeated authors.
function enqueue(id: number, load: Load) {
  if (!pending.size)
    queueMicrotask(() => {
      const ids = [...pending].filter((key) => listeners.has(key));
      pending.clear();
      while (ids.length) {
        const batch = ids.splice(0, 100);
        const stamp = Symbol();
        batch.forEach((key) => versions.set(key, stamp));
        void load(batch)
          .then((rows) => {
            const byId = new Map(rows.map((row) => [row.userId, row]));
            batch.forEach((key) => {
              if (versions.get(key) === stamp) updateFrame(key, byId.get(key));
            });
          })
          .catch(() => {
            /* Avatars remain usable without decoration. */
          });
      }
    });
  pending.add(id);
}

// A single focus handler keeps all visible users in the same microtask batch.
let refresh: (() => void) | undefined;

export function WornFrame({ userId, animate }: { userId: number; animate?: boolean }) {
  const load = useGooseRuntime().api.users?.frameDisplays;
  const [item, setItem] = useState<FrameDisplay | undefined>(() => cached(userId));
  useLayoutEffect(() => {
    if (!userId || !load) return;
    setItem(cached(userId));
    const group = listeners.get(userId) ?? new Set<Listener>();
    listeners.set(userId, group);
    group.add(setItem);
    enqueue(userId, load);
    if (!refresh) {
      refresh = () => listeners.forEach((_, id) => enqueue(id, load));
      window.addEventListener("focus", refresh);
    }
    return () => {
      group.delete(setItem);
      if (!group.size) {
        listeners.delete(userId);
        versions.delete(userId);
      }
      if (!listeners.size && refresh) {
        window.removeEventListener("focus", refresh);
        refresh = undefined;
      }
    };
  }, [load, userId]);
  useEffect(() => {
    if (!item?.expiresAt) return;
    const until = Date.parse(item.expiresAt);
    let timer: number;
    function tick() {
      const ms = until - Date.now();
      if (ms <= 0) setItem(undefined);
      else timer = window.setTimeout(tick, Math.min(ms, 2147483647));
    }
    tick();
    return () => window.clearTimeout(timer);
  }, [item]);
  return item?.userId === userId ? <AvatarFrameImage url={item.url} animate={animate} /> : null;
}
