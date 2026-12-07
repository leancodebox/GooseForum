import { adminText, getAdminDictionary } from "@gooseforum/i18n/admin";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { GooseAdminApi } from "@gooseforum/client";
import { RegistrationAgreementsPage } from "./registration-agreements-page";

const text = getAdminDictionary("admin.settings", "zh");

afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

it("saves the selected agreement translation without changing the other documents", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
  const terms = { title: "Terms", body: "Original terms" };
  const privacy = { title: "Privacy", body: "Original privacy" };
  const agreements = { en: { terms, privacy }, zh: { terms: { title: "服务条款", body: "正文" }, privacy } };
  const saveAgreement = vi.fn().mockResolvedValue(null);
  const api = { settings: {
    agreements: vi.fn().mockResolvedValue({ defaultLocale: "en", agreements }),
    saveAgreement, previewAgreement: vi.fn(),
  }} as unknown as GooseAdminApi;
  const user = userEvent.setup();
  render(<RegistrationAgreementsPage title="注册协议" editorText={adminText("zh", "admin.content-settings")} api={api} text={adminText("zh", "admin.settings")} />);
  await user.click(await screen.findByRole("button", { name: "Privacy" }));
  await user.type(screen.getByRole("textbox", { name: text.agreementTitle }), " notice");
  await user.click(screen.getByRole("button", { name: text.save }));
  expect(saveAgreement).toHaveBeenCalledWith("en", "privacy", {...privacy, title: "Privacy notice"});
});
