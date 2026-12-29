import { useEffect, useState } from "react";
import type { FrameDisplay } from "@gooseforum/client";
import { useGooseRuntime } from "@gooseforum/runtime";
import { AvatarFrameImage } from "@gooseforum/ui/components/avatar-frame";

type Load = (ids: number[]) => Promise<FrameDisplay[]>;
type Listener = (item?: FrameDisplay) => void;
const listeners = new Map<number, Set<Listener>>();
const pending = new Set<number>();
const versions = new Map<number, symbol>();

export function updateFrame(id: number, frame?: FrameDisplay) {
  if (!listeners.has(id)) return;
  versions.delete(id);
  listeners.get(id)?.forEach((fn) => fn(frame));
}

// Collect visible avatars across components in the same render, including repeated authors.
function enqueue(id: number, load: Load) {
  if (!pending.size)
    setTimeout(() => {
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
              if (versions.get(key) === stamp)
                updateFrame(key, byId.get(key));
            });
          })
          .catch(() => {
            /* Avatars remain usable without decoration. */
          });
      }
    }, 16);
  pending.add(id);
}

export function WornFrame({ userId, animate }: { userId: number; animate?: boolean }) {
  const load = useGooseRuntime().api.users?.frameDisplays;
  const [item, setItem] = useState<FrameDisplay>();
  useEffect(() => {
    if (!userId || !load) return;
    const group = listeners.get(userId) ?? new Set<Listener>();
    listeners.set(userId, group);
    group.add(setItem);
    enqueue(userId, load);
    const refresh = () => enqueue(userId, load);
    window.addEventListener("focus", refresh);
    return () => {
      window.removeEventListener("focus", refresh);
      group.delete(setItem);
      if (!group.size) {
        listeners.delete(userId);
        versions.delete(userId);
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
