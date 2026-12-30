import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { GooseAdminApi } from "@gooseforum/client";
import AIPage from "./ai-page";
import TopicSummaryPage from "./topic-summary-page";
import { useAISettings } from "./ai-settings";

afterEach(cleanup);
vi.stubGlobal(
  "ResizeObserver",
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);

it("retries only the read after a committed save and uses the refreshed revision", async () => {
  const read = vi.fn().mockResolvedValueOnce({ revision: 7 })
    .mockRejectedValueOnce(new Error("offline")).mockResolvedValue({ revision: 8 });
  const write = vi.fn().mockResolvedValue(undefined);
  const text = (key: string) => key;
  function Form() {
    const { data, fallback, save } = useAISettings<{ revision: number }>(read, write, text);
    if (!data) return fallback;
    return <button onClick={() => save(data)}>save {data.revision}</button>;
  }
  const user = userEvent.setup();
  render(<Form />);
  await user.click(await screen.findByText("save 7"));
  expect((await screen.findByRole("alert")).textContent).toContain("themeApplied");
  expect(screen.queryByText("save 7")).toBeNull();
  await user.click(screen.getByRole("button", { name: "refreshSettings" }));
  await screen.findByText("save 8");
  expect(write).toHaveBeenCalledTimes(1);
  expect(read).toHaveBeenCalledTimes(3);
});

it("tests an unsaved model directly without saving or enabling the service", async () => {
  Object.defineProperty(HTMLElement.prototype, "hasPointerCapture", {
    configurable: true,
    value: () => false,
  });
  Object.defineProperty(HTMLElement.prototype, "scrollIntoView", {
    configurable: true,
    value: vi.fn(),
  });
  const settings = {
    ai: async () => ({
      revision: 7,
      enabled: false,
      providers: [],
      defaultModel: null,
    }),
    testAI: vi.fn().mockResolvedValue({
      text: "OK",
      elapsed: 10,
      inputTokens: 2,
      outputTokens: 1,
    }),
    saveAI: vi.fn(),
  };
  const api = { settings } as unknown as GooseAdminApi;
  const user = userEvent.setup();
  render(<AIPage api={api} text={(key) => key} />);
  await user.click(await screen.findByRole("button", { name: "aiAdd" }));
  await user.click(screen.getByRole("combobox", { name: "aiPreset" }));
  await user.click(await screen.findByRole("option", { name: "DeepSeek" }));
  await user.click(screen.getByRole("tab", { name: "aiModels" }));
  expect(
    (
      screen.getByRole("button", {
        name: "testConnection",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
  await user.click(screen.getByRole("button", { name: "aiAddModel" }));
  await user.click(
    await screen.findByRole("menuitem", { name: "aiManualModel" }),
  );
  await user.type(screen.getByLabelText("Model ID"), "test-model");
  await user.click(screen.getByRole("button", { name: "testConnection" }));
  await screen.findByText("OK");
  expect(settings.testAI).toHaveBeenCalledWith({
    revision: 7,
    modelId: "test-model",
    provider: expect.objectContaining({
      protocol: "chat",
      proxy: { mode: "direct" },
    }),
  });
  expect(settings.saveAI).not.toHaveBeenCalled();

  let finish!: (value: { text: string }) => void;
  settings.testAI.mockReturnValueOnce(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  await user.click(screen.getByRole("button", { name: "testConnection" }));
  await user.type(screen.getByLabelText("Model ID"), "-new");
  await act(async () => finish({ text: "stale" }));
  expect(screen.queryByText("stale")).toBeNull();
  const choose = async (name: string) => {
    await user.click(screen.getByRole("combobox", { name: "aiTestModel" }));
    await user.click(await screen.findByRole("option", { name }));
    await user.click(screen.getByRole("button", { name: "testConnection" }));
    await screen.findByText("OK");
  };
  await user.click(screen.getByRole("button", { name: "aiAddModel" }));
  await user.click(
    await screen.findByRole("menuitem", { name: /aiProviderDefault/ }),
  );
  await choose("aiProviderDefault");
  expect(settings.testAI).toHaveBeenLastCalledWith({
    revision: 7,
    provider: expect.any(Object),
    modelId: "@provider-default",
  });
  await choose("test-model-new");
  expect(settings.testAI).toHaveBeenLastCalledWith({
    revision: 7,
    provider: expect.any(Object),
    modelId: "test-model-new",
  });
  expect(settings.saveAI).not.toHaveBeenCalled();
  await user.click(screen.getByRole("tab", { name: "aiBasic" }));
  await user.click(screen.getByRole("combobox", { name: "aiProtocol" }));
  await user.click(
    await screen.findByRole("option", { name: "Google Gemini" }),
  );
  expect(await screen.findByText("aiConfirmGemini")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "cancel" }));
  await user.click(screen.getByRole("button", { name: "save" }));
  expect(settings.saveAI).toHaveBeenCalledTimes(1);
  expect(settings.saveAI.mock.calls[0][0].providers[0]).toMatchObject({
    name: "DeepSeek",
    protocol: "chat",
    proxy: { mode: "direct" },
    models: [
      { id: "test-model-new" },
      { id: "@provider-default", enabled: true, maxTokens: 2048 },
    ],
  });
});

it("tests external summaries without loading AI credentials or saving settings", async () => {
  const settings = {
    topicSummary: async () => ({
      revision: 3,
      method: "external",
      minLength: 500,
      maxInput: 8000,
      targetLength: 150,
      url: "https://example.org",
      hasToken: true,
    }),
    ai: vi.fn(),
    previewTopicSummary: vi
      .fn()
      .mockResolvedValue({ summary: "Test result", length: 11, elapsed: 30 }),
    saveTopicSummary: vi.fn(),
  };
  const user = userEvent.setup();
  render(
    <TopicSummaryPage
      api={{ settings } as unknown as GooseAdminApi}
      text={(key) => key}
    />,
  );
  const url = await screen.findByLabelText("storageServiceUrl");
  await user.type(url, "/new");
  expect(screen.getByText("aiSummaryTokenChanged")).toBeTruthy();
  await user.click(screen.getByLabelText("aiClear"));
  await user.click(screen.getByRole("button", { name: "aiSummaryPreview" }));
  await user.type(screen.getByLabelText("aiSummaryBody"), "Example input");
  await user.click(screen.getByRole("button", { name: "aiSummaryRun" }));
  await screen.findByText("Test result");
  expect(settings.previewTopicSummary).toHaveBeenCalledWith(
    expect.objectContaining({
      url: "https://example.org/new",
      clearToken: true,
    }),
    "Example input",
  );
  expect(settings.ai).not.toHaveBeenCalled();
  expect(settings.saveTopicSummary).not.toHaveBeenCalled();
});
it("guides admins to model services when AI is off", async () => {
  const settings = {
    topicSummary: async () => ({ method: "model", model: null }),
    ai: async () => ({ enabled: false, providers: [], defaultModel: null }),
  };
  render(
    <TopicSummaryPage
      api={{ settings } as unknown as GooseAdminApi}
      text={(key) => key}
    />,
  );
  const setup = await screen.findByRole("link", { name: "aiSummarySetup" });
  expect(setup.getAttribute("href")).toBe("/admin/ai/providers");
  expect(screen.getByText("aiSummarySetupHint")).toBeTruthy();
  expect(screen.queryByLabelText("aiPrompt")).toBeNull();
});
it("saves the model choice through the independent summary endpoint", async () => {
  const config = {
    method: "model",
    revision: 3,
    model: null,
    prompt: "custom",
    defaultPrompt: "Default",
    minLength: 500,
    maxInput: 8000,
    targetLength: 150,
    url: "",
  };
  const settings = {
    topicSummary: async () => config,
    ai: async () => ({
      revision: 9,
      enabled: true,
      defaultModel: { providerId: "a", modelId: "model" },
      providers: [
        {
          id: "a",
          name: "Test",
          enabled: true,
          models: [{ id: "model", enabled: true }],
        },
      ],
    }),
    saveAI: vi.fn(),
    saveTopicSummary: vi.fn(),
  };
  const user = userEvent.setup();
  render(
    <TopicSummaryPage
      api={{ settings } as unknown as GooseAdminApi}
      text={(key) => key}
    />,
  );
  await screen.findByLabelText("aiSummaryModel");
  await user.click(screen.getByRole("button", { name: "aiPromptReset" }));
  await user.click(screen.getByRole("button", { name: "save" }));
  expect(settings.saveTopicSummary).toHaveBeenCalledWith({
    ...config,
    modelRevision: 9,
    prompt: "Default",
  });
  expect(settings.saveAI).not.toHaveBeenCalled();
});
