import { adminText, adminTranslations, getAdminDictionary } from "@gooseforum/i18n/admin";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { GooseAdminApi } from "@gooseforum/client";
import { RegistrationAgreementsPage } from "./registration-agreements-page";

const text = getAdminDictionary("admin.settings", "zh");

afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

it("preserves edits to the selected translation when the admin interface language changes", async () => {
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
  const { rerender } = render(<RegistrationAgreementsPage title="注册协议" editorText={adminText("zh", "admin.content-settings")} api={api} text={adminText("zh", "admin.settings")} />);
  await user.click(await screen.findByRole("button", { name: "Privacy" }));
  await user.type(screen.getByRole("textbox", { name: text.agreementTitle }), " notice");
  await adminTranslations.prepare("en", ["admin.settings", "admin.content-settings"]);
  rerender(<RegistrationAgreementsPage title="Registration agreements" editorText={adminText("en", "admin.content-settings")} api={api} text={adminText("en", "admin.settings")} />);
  await user.click(screen.getByRole("button", { name: getAdminDictionary("admin.settings", "en").save }));
  expect(saveAgreement).toHaveBeenCalledWith("en", "privacy", {...privacy, title: "Privacy notice"});
});
