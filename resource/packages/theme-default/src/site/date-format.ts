import type { TFunction } from "i18next";

export function formatDate(value: string, locale: string) {
  const date = new Date(value.includes("T") ? value : value.replace(" ", "T"));
  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat(locale, {
        dateStyle: "medium",
        timeStyle: "short",
      }).format(date);
}

export function formatTopicActivityTime(value: string, t: TFunction<"site.home">) {
  const time = new Date(value.includes("T") ? value : value.replace(" ", "T")).getTime();
  if (!Number.isFinite(time)) return value;
  const seconds = Math.max(0, Math.floor((Date.now() - time) / 1000));
  if (seconds < 60) return t("justNow");
  if (seconds < 3600)
    return t("minuteAgo", { count: Math.floor(seconds / 60) });
  if (seconds < 86400)
    return t("hourAgo", { count: Math.floor(seconds / 3600) });
  if (seconds < 604800)
    return t("dayAgo", { count: Math.floor(seconds / 86400) });
  return value.slice(0, 10);
}
