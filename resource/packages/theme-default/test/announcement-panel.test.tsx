import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GooseI18nProvider } from "@gooseforum/runtime/i18n";
import { AnnouncementPanel } from "../src/site/content/announcement-panel";

const announcement = {
  enabled: true, html: "", publishedAt: Date.parse("2026-10-03T10:00:00Z"),
  items: [{ id: "a", title: "First", html: "<p>First body</p>" }, { id: "b", title: "Second", html: "<p>Second body</p>" }],
};
function panel(value = announcement) {
  return <GooseI18nProvider locale="en"><AnnouncementPanel announcement={value} /></GooseI18nProvider>;
}
beforeEach(() => {
  localStorage.clear();
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-10-03T11:00:00Z"));
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
});
afterEach(() => { cleanup(); vi.useRealTimers(); vi.restoreAllMocks(); localStorage.clear(); });

it("rotates plain previews and expands the active notice without switching while reading", () => {
  render(panel({ ...announcement, items: [
    { id: "a", title: "News", html: "<h2>News</h2><p>See <a href='/post'>details</a></p>" },
    { id: "b", title: "", html: "<p>Second</p><p>body</p>" },
  ] }));
  expect(screen.getByText("News").parentElement?.textContent).toBe("News · See details");
  expect(screen.queryByRole("link")).toBeNull();
  act(() => vi.advanceTimersByTime(6000));
  expect(screen.getByText("Second body")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Expand announcement" }));
  act(() => vi.advanceTimersByTime(18000));
  expect(screen.getByText("Second")).toBeTruthy();
  expect(screen.getByText("body")).toBeTruthy();
});

it("uses image alt or a localized fallback without mounting images", () => {
  render(panel({ ...announcement, items: [
    { id: "a", title: "", html: '<img alt="Event poster" src="/poster.jpg">' },
    { id: "b", title: "", html: '<img src="/notice.jpg">' },
  ] }));
  expect(screen.getByText("Event poster")).toBeTruthy();
  act(() => vi.advanceTimersByTime(6000));
  expect(screen.getByText("Image announcement")).toBeTruthy();
  expect(document.querySelector("img")).toBeNull();
});

it("pauses while hovered or hidden and starts a fresh interval when visible", () => {
  render(panel());
  const bar = screen.getByRole("complementary");
  fireEvent.pointerOver(bar);
  act(() => vi.advanceTimersByTime(7000));
  expect(screen.getByText("1/2")).toBeTruthy();
  fireEvent.pointerOut(bar);
  const state = vi.spyOn(document, "visibilityState", "get");
  state.mockReturnValue("hidden");
  fireEvent(document, new Event("visibilitychange"));
  act(() => vi.advanceTimersByTime(7000));
  expect(screen.getByText("1/2")).toBeTruthy();
  state.mockReturnValue("visible");
  fireEvent(document, new Event("visibilitychange"));
  act(() => vi.advanceTimersByTime(6000));
  expect(screen.getByText("2/2")).toBeTruthy();
});

it("resumes after a pointer collapse even when the button retains focus", () => {
  render(panel());
  const trigger = screen.getByRole("button", { name: "Expand announcement" });
  fireEvent.pointerOver(trigger);
  act(() => trigger.focus());
  fireEvent.click(trigger, { detail: 1 });
  fireEvent.click(trigger, { detail: 1 });
  fireEvent.pointerOut(trigger);
  expect(document.activeElement).toBe(trigger);
  act(() => vi.advanceTimersByTime(6000));
  expect(screen.getByText("2/2")).toBeTruthy();
});

it("pauses for keyboard focus and respects reduced motion", () => {
  const motion = Object.assign(new EventTarget(), { matches: false });
  vi.stubGlobal("matchMedia", () => motion);
  try {
    render(panel());
    const expand = screen.getByRole("button", { name: "Expand announcement" });
    act(() => expand.focus());
    act(() => vi.advanceTimersByTime(6000));
    expect(screen.getByText("1/2")).toBeTruthy();
    act(() => expand.blur());
    act(() => vi.advanceTimersByTime(6000));
    expect(screen.getByText("2/2")).toBeTruthy();
    motion.matches = true;
    motion.dispatchEvent(new Event("change"));
    act(() => vi.advanceTimersByTime(6000));
    expect(screen.getByText("2/2")).toBeTruthy();
  } finally {
    vi.unstubAllGlobals();
  }
});

it("keeps a single announcement expanded by default", () => {
  render(panel({ ...announcement, items: announcement.items.slice(0, 1) }));
  expect(screen.getByText("First body")).toBeTruthy();
});

it("keeps the current announcement until a reader explicitly switches it when expanded", () => {
  render(panel());
  fireEvent.click(screen.getByRole("button", { name: "Expand announcement" }));
  act(() => { vi.advanceTimersByTime(60000); });
  expect(screen.getByText("First body")).toBeTruthy();
  expect(screen.queryByText("Second body")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Announcement 2: Second" }));
  act(() => { vi.advanceTimersByTime(60000); });
  expect(screen.getByText("Second body")).toBeTruthy();
  expect(screen.queryByText("First body")).toBeNull();
});

it("preserves the selection when folded and resets selection and read status after a precise total timestamp change", () => {
  const view = render(panel());
  fireEvent.click(screen.getByRole("button", { name: "Mark announcement as read" }));
  expect(localStorage.getItem("goose:announcement:last-read-published-at")).toBe(String(announcement.publishedAt));
  fireEvent.click(screen.getByRole("button", { name: "Expand announcement" }));
  fireEvent.click(screen.getByRole("button", { name: "Announcement 2: Second" }));
  fireEvent.click(screen.getByRole("button", { name: "Collapse announcement" }));
  act(() => { vi.advanceTimersByTime(6000); });
  fireEvent.click(screen.getByRole("button", { name: "Expand announcement" }));
  expect(screen.getByText("Second body")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Collapse announcement" }));
  view.rerender(panel({ ...announcement, publishedAt: announcement.publishedAt + 1 }));
  expect(screen.getByText("1/2")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Expand announcement" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Mark announcement as read" })).toBeTruthy();
  expect(document.querySelector('[data-animate="true"]')).toBeNull();
});

it("treats an empty item list as authoritative over legacy HTML", () => {
  render(panel({ ...announcement, html: "<p>Old notice</p>", items: [] }));
  expect(screen.queryByRole("complementary")).toBeNull();
});

it("preserves old date-string read markers when the payload uses milliseconds", () => {
  localStorage.setItem("goose:announcement:last-read-published-at", "2026-10-03T10:00:00Z");
  const view = render(panel());
  expect(screen.queryByRole("button", { name: "Mark announcement as read" })).toBeNull();
  view.rerender(panel({ ...announcement, publishedAt: announcement.publishedAt + 1 }));
  expect(screen.getByRole("button", { name: "Mark announcement as read" })).toBeTruthy();
});
