import { act, cleanup, render } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { GooseRuntimeProvider, type GooseRuntime } from "@gooseforum/runtime";
import type { FrameDisplay } from "@gooseforum/client";
import { updateFrame, WornFrame } from "../src/site/users/worn-frame";

const url = "/static/frames/goose.svg";
function avatars(ids: number[], frameDisplays: (ids: number[]) => Promise<FrameDisplay[]>) {
  const runtime = { api: { users: { frameDisplays } } } as unknown as GooseRuntime;
  return <GooseRuntimeProvider runtime={runtime}>
    {ids.map((id, index) => <WornFrame key={index} userId={id} />)}
  </GooseRuntimeProvider>;
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("batches before the next timer, deduplicates authors and respects the 100 ID limit", async () => {
  const load = vi.fn(async (_ids: number[]) => []);
  const ids = Array.from({ length: 101 }, (_, index) => index + 1);
  render(avatars([...ids, 1, 2], load));
  await act(async () => { await Promise.resolve(); });
  expect(load.mock.calls).toEqual([[ids.slice(0, 100)], [[101]]]);
});

it("paints cached decorations on mount and discards late responses after removal", async () => {
  const frame = { userId: 201, url };
  const first = render(avatars([201], async () => [frame]));
  await act(async () => { await Promise.resolve(); });
  first.unmount();
  let resolve!: (items: FrameDisplay[]) => void;
  const pending = new Promise<FrameDisplay[]>((done) => { resolve = done; });
  const second = render(avatars([201], () => pending));
  expect(second.container.querySelector("img")?.getAttribute("src")).toContain(url);
  await act(async () => { await Promise.resolve(); });
  act(() => updateFrame(201));
  await act(async () => resolve([frame]));
  expect(second.container.querySelector("img")).toBeNull();
});

it("never reuses an expired grant or the previous author's frame", async () => {
  vi.useFakeTimers();
  const load = () => new Promise<FrameDisplay[]>(() => {});
  updateFrame(301, { userId: 301, url, expiresAt: new Date(Date.now() + 1000).toISOString() });
  const view = render(avatars([301], load));
  expect(view.container.querySelector("img")).not.toBeNull();
  view.rerender(avatars([302], load));
  expect(view.container.querySelector("img")).toBeNull();
  act(() => vi.advanceTimersByTime(1001));
  view.rerender(avatars([301], load));
  expect(view.container.querySelector("img")).toBeNull();
});

it("expires unconfirmed cache entries without shortening confirmed grants", async () => {
  vi.useFakeTimers();
  const frames = [401, 402].map((userId) => ({ userId, url }));
  frames.forEach((frame) => updateFrame(frame.userId, frame));
  const view = render(avatars([401, 402], async () => { throw new Error("offline"); }));
  await act(async () => { await vi.advanceTimersByTimeAsync(0); });
  expect(view.container.querySelectorAll("img")).toHaveLength(2);
  act(() => updateFrame(402, frames[1]));
  act(() => vi.advanceTimersByTime(60_001));
  expect(view.container.querySelectorAll("img")).toHaveLength(1);
});

it("does not render a grant that expired while the response was in flight", async () => {
  const stale = { userId: 501, url, expiresAt: new Date(Date.now() - 1000).toISOString() };
  const view = render(avatars([501], async () => [stale]));
  await act(async () => { await Promise.resolve(); });
  expect(view.container.querySelector("img")).toBeNull();
});
