import { adminText, type Dictionary } from "@gooseforum/i18n/admin";
type Messages = Dictionary<"admin.system-settings">;
import type { AuthLocale } from "@gooseforum/runtime/i18n/auth";

export type SystemSettingsTextKey = Exclude<keyof Messages,"interaction"> | `interaction.${keyof Messages["interaction"]}`;
export function createSystemSettingsText(l: AuthLocale): (key: SystemSettingsTextKey) => string {
  return adminText(l, "admin.system-settings");
}
