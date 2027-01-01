import { adminText, type Dictionary } from "@gooseforum/i18n/admin";
type Messages = Dictionary<"admin.page-config">;
import type { AuthLocale } from "@gooseforum/runtime/i18n/auth";

export type PageConfigTextKey = keyof Messages;
export function createPageConfigText(locale: AuthLocale): (key: PageConfigTextKey) => string {
  return adminText(locale, "admin.page-config");
}
