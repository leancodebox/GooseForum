import { describe, expect, it, vi } from 'vitest'
import { GooseClientError } from "@gooseforum/client";
import { errorMessage } from "./error-message";
import { prepareAdminTranslations } from "./translation-loader";

vi.mock("../host/browser-runtime", () => ({ detectBrowserLocale: () => "zh" }));

describe('errorMessage', () => {
  it('keeps useful Error messages', () => {
    expect(errorMessage(new Error('server rejected request'), 'fallback')).toBe('server rejected request')
  })

  it('uses the fallback for non-Error rejection values', () => {
    expect(errorMessage({ message: 'hidden object' }, 'Unable to load')).toBe('Unable to load')
    expect(errorMessage(null, 'Unable to load')).toBe('Unable to load')
  })
})

it("translates server messages without exposing unknown codes", async () => {
  await prepareAdminTranslations("zh");
  const failure = (messageCode: string) => new GooseClientError(messageCode, { messageCode });
  expect(errorMessage(failure("common.operation.failed"), "fallback")).toBe("操作失败，请稍后重试。");
  expect(errorMessage(failure("unknown.code"), "fallback")).toBe("fallback");
});
