import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import type { GooseAdminApi } from "@gooseforum/client";
import AIPage from "./ai-page";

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
    testAI: vi
      .fn()
      .mockResolvedValue({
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
  await user.click(screen.getByRole("button", { name: "aiAddModel" }));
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
  settings.testAI.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  await user.click(screen.getByRole("button", { name: "testConnection" }));
  await user.type(screen.getByLabelText("Model ID"), "-new");
  await act(async () => finish({ text: "stale" }));
  expect(screen.queryByText("stale")).toBeNull();
});
