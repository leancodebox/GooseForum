import { getAdminDictionary } from "@gooseforum/i18n/admin";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { AdminTopic, GooseAdminApi } from "@gooseforum/client";

import { PostsManagementPage } from "./posts-management-page";
import { prepareAdminListData } from "../list-data";

const messages = getAdminDictionary("admin.posts", "zh");

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function topic(id: number, title: string): AdminTopic {
  return {
    id,
    title,
    moderationStatus: "pending",
    moderationReason: "",
    moderationVersion: 0,
    categoryId: [],
    userId: 7,
    username: "alice",
    userAvatarUrl: "",
    topicStatus: 1,
    processStatus: 0,
    deleted: false,
    viewCount: 0,
    replyCount: 0,
    likeCount: 0,
    pinWeight: 0,
    createdAt: "2026-11-14T00:00:00Z",
  };
}

it.each([true, false])("retries only unavailable categories, including a valid empty response (prefetch: %s)", async (prefetch) => {
  window.history.replaceState({}, "", "/admin/posts");
  const list = vi.fn().mockResolvedValue({ list: [topic(1, "Review me")], hasNext: false });
  const categories = vi.fn().mockRejectedValueOnce(new Error("offline")).mockResolvedValue([]);
  const api = { topics: { list }, categories: { list: categories } } as unknown as GooseAdminApi;
  const prepared = prefetch && await prepareAdminListData(api, new URL(window.location.href));
  const text = (key: keyof typeof messages) => messages[key];
  render(<PostsManagementPage api={api} text={text} initialData={prepared && prepared.kind === "posts" ? prepared.data : undefined} />);
  const alert = await screen.findByRole("alert");
  await screen.findByText("Review me");
  await userEvent.click(within(alert).getByRole("button"));
  await screen.findByRole("combobox", { name: messages.allCategories });
  expect(screen.queryByRole("alert")).toBeNull();
  expect(categories).toHaveBeenCalledTimes(2);
  expect(list).toHaveBeenCalledTimes(1);
});

it("reviews selected topics through the batch contract and refreshes the page", async () => {
  window.history.replaceState({}, "", "/admin/posts");
  const list = vi.fn().mockResolvedValue({ list: [topic(1, "主题一"), topic(2, "主题二")], total: 2, page: 1, pageSize: 10, hasNext: false });
  const reviewBatch = vi.fn().mockResolvedValue({ items: [{ id: 1, success: true }] });
  const api = { topics: { list, reviewBatch }, categories: { list: vi.fn().mockResolvedValue([]) } } as unknown as GooseAdminApi;
  const user = userEvent.setup();

  render(<PostsManagementPage api={api} text={(key) => messages[key]} initialData={{
    query: { kind: "topic", page: 1, pageSize: 10, search: "", moderationStatus: "all", categoryId: "all" },
    result: { list: [topic(1, "主题一"), topic(2, "主题二")], total: 2, page: 1, pageSize: 10, hasNext: false },
    categories: [],
  }} />);

  await user.click(screen.getAllByRole("checkbox", { name: "选择 主题一" })[0]);
  await user.click(screen.getByRole("button", { name: /^通过$/ }));
  const dialog = screen.getByRole("dialog");
  await user.type(within(dialog).getByPlaceholderText(messages.reviewReason), "已确认");
  await user.click(within(dialog).getByRole("button", { name: /^通过$/ }));

  await waitFor(() => expect(reviewBatch).toHaveBeenCalledWith("topic", {
    items: [{ id: 1, version: 0 }], action: "approve", reason: "已确认",
  }));
  await waitFor(() => expect(list).toHaveBeenCalled());
});

it("keeps failed batch items selected for an immediate retry", async () => {
  window.history.replaceState({}, "", "/admin/posts");
  const list = vi.fn().mockResolvedValue({ list: [topic(1, "主题一"), topic(2, "主题二")], total: 2, page: 1, pageSize: 10, hasNext: false });
  const reviewBatch = vi.fn().mockResolvedValue({ items: [{ id: 1, success: false }, { id: 2, success: true }] });
  const api = { topics: { list, reviewBatch }, categories: { list: vi.fn().mockResolvedValue([]) } } as unknown as GooseAdminApi;
  const user = userEvent.setup();

  render(<PostsManagementPage api={api} text={(key) => messages[key]} initialData={{
    query: { kind: "topic", page: 1, pageSize: 10, search: "", moderationStatus: "all", categoryId: "all" },
    result: { list: [topic(1, "主题一"), topic(2, "主题二")], total: 2, page: 1, pageSize: 10, hasNext: false },
    categories: [],
  }} />);

  await user.click(screen.getAllByRole("checkbox", { name: "选择 主题一" })[0]);
  await user.click(screen.getAllByRole("checkbox", { name: "选择 主题二" })[0]);
  await user.click(screen.getByRole("button", { name: /^通过$/ }));
  const dialog = screen.getByRole("dialog");
  await user.type(within(dialog).getByPlaceholderText(messages.reviewReason), "再次确认");
  await user.click(within(dialog).getByRole("button", { name: /^通过$/ }));

  await waitFor(() => expect(reviewBatch).toHaveBeenCalled());
  await waitFor(() => expect(screen.getByText("1", { selector: "span[aria-live] > span" })).toBeTruthy());
  expect(screen.getAllByRole("checkbox", { name: "选择 主题一" }).every((checkbox) => (checkbox as HTMLButtonElement).getAttribute("aria-checked") === "true")).toBe(true);
  expect(screen.getAllByRole("checkbox", { name: "选择 主题二" }).every((checkbox) => (checkbox as HTMLButtonElement).getAttribute("aria-checked") !== "true")).toBe(true);
});

it("selects the whole topic page from the mobile toolbar", async () => {
  window.history.replaceState({}, "", "/admin/posts");
  const api = { topics: { list: vi.fn(), reviewBatch: vi.fn() }, categories: { list: vi.fn().mockResolvedValue([]) } } as unknown as GooseAdminApi;
  const user = userEvent.setup();

  render(<PostsManagementPage api={api} text={(key) => messages[key]} initialData={{
    query: { kind: "topic", page: 1, pageSize: 10, search: "", moderationStatus: "all", categoryId: "all" },
    result: { list: [topic(1, "主题一"), topic(2, "主题二")], total: 2, page: 1, pageSize: 10, hasNext: false },
    categories: [],
  }} />);

  const approve = screen.getByRole("button", { name: messages.approve }) as HTMLButtonElement;
  expect(approve.disabled).toBe(true);
  expect(screen.queryByText(messages.active)).toBeNull();
  await user.click(screen.getByRole("checkbox", { name: messages.selectAll }));
  expect(screen.getByRole("button", { name: messages.approve })).toBe(approve);
  expect(approve.disabled).toBe(false);

  expect(screen.getByText("2", { selector: "span[aria-live] > span" })).toBeTruthy();
});

it("clears selected topics when the list is refreshed", async () => {
  window.history.replaceState({}, "", "/admin/posts");
  const list = vi.fn().mockResolvedValue({ list: [topic(1, "主题一")], total: 1, page: 1, pageSize: 10, hasNext: false });
  const api = { topics: { list, reviewBatch: vi.fn() }, categories: { list: vi.fn().mockResolvedValue([]) } } as unknown as GooseAdminApi;
  const user = userEvent.setup();

  render(<PostsManagementPage api={api} text={(key) => messages[key]} initialData={{
    query: { kind: "topic", page: 1, pageSize: 10, search: "", moderationStatus: "all", categoryId: "all" },
    result: { list: [topic(1, "主题一")], total: 1, page: 1, pageSize: 10, hasNext: false },
    categories: [],
  }} />);

  await user.click(screen.getAllByRole("checkbox", { name: "选择 主题一" })[0]);
  expect(screen.getByText("1", { selector: "span[aria-live] > span" })).toBeTruthy();
  await user.click(screen.getByRole("button", { name: messages.refresh }));
  await waitFor(() => expect(list).toHaveBeenCalled());
  expect(screen.queryByText("1", { selector: "span[aria-live] > span" })).toBeNull();
});

it("retains the previous page during loading and failure, then retries the requested page", async () => {
  window.history.replaceState({}, "", "/admin/posts");
  let reject!: (err: Error) => void;
  const list = vi.fn().mockReturnValueOnce(new Promise((_, fail) => { reject = fail; }))
    .mockResolvedValue({ list: [topic(11, "第二页")], hasNext: false });
  const api = { topics: { list } } as unknown as GooseAdminApi;
  const user = userEvent.setup();
  render(<PostsManagementPage api={api} text={key => messages[key]} initialData={{
    query: { kind: "topic", page: 1, pageSize: 10, search: "", moderationStatus: "all", categoryId: "all" },
    result: { list: [topic(1, "第一页")], page: 1, pageSize: 10, hasNext: true, total: 11 },
    categories: [],
  }} />);
  const original = screen.getByText("第一页");
  await user.click(screen.getByRole("button", { name: messages.next }));
  expect(screen.getByText("第一页")).toBe(original);
  expect(original.closest("[inert]")).toBeTruthy();
  expect(screen.getByText("1-1")).toBeTruthy();
  reject(new Error("offline"));
  await screen.findByRole("alert");
  expect(screen.getByText("第一页")).toBe(original);
  await user.click(screen.getByRole("button", { name: messages.refresh }));
  await screen.findByText("第二页");
  expect(screen.getByText("11-11")).toBeTruthy();
  expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 }));
});

it("uses the same list for replies with their author, floor and creation time", async () => {
  window.history.replaceState({}, "", "/admin/posts");
  const reviewPosts = vi.fn().mockResolvedValue({ list: [{
    ...topic(3, "标题"), topicId: 1, topicTitle: "所属主题", content: "回复内容", postNo: 7,
    moderationStatus: "rejected", processStatus: 1,
    updatedAt: "2026-11-16T00:00:00Z",
  }] });
  const api = { topics: { reviewPosts } } as unknown as GooseAdminApi;
  const user = userEvent.setup();
  render(<PostsManagementPage api={api} text={key => messages[key]} initialData={{
    query: { kind: "topic", page: 1, pageSize: 10, search: "", moderationStatus: "all", categoryId: "all" },
    result: { list: [topic(1, "所属主题")], page: 1, pageSize: 10, hasNext: false, total: 1 },
    categories: [],
  }} />);
  await user.click(screen.getByRole("tab", { name: messages.replies }));
  await screen.findByText("回复内容");
  const row = within(screen.getByRole("article"));
  row.getByText("alice");
  row.getByText("#7");
  row.getByText(messages.rejected);
  row.getByText("2026-11-14 00:00");
  await user.click(row.getByText("回复内容"));
  expect(screen.getByRole("dialog")).toBeTruthy();
});
