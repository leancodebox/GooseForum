import { GooseClientError } from "@gooseforum/client";
import { runtimeText } from "@gooseforum/i18n";
import { adminText } from "@gooseforum/i18n/admin";
import { detectBrowserLocale } from "../host/browser-runtime";

export function errorMessage(reason: unknown, fallback: string) {
  if (reason instanceof GooseClientError && reason.messageCode) {
    const translate = adminText(detectBrowserLocale(), "shared.serverMessages");
    const message = runtimeText(translate, reason.messageCode, { replace: reason.params ?? {} });
    if (message !== reason.messageCode) return message;
    if (reason.message === reason.messageCode) return fallback;
  }
  return reason instanceof Error && reason.message ? reason.message : fallback;
}
