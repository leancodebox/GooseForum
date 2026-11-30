import { useTranslation } from "react-i18next";
import { useGooseRuntime } from "@gooseforum/runtime";

const options = { all: "qaAll", discussion: "qaDiscussion", question: "qaQuestion", unsolved: "qaUnsolved", solved: "qaSolved" } as const;

export function QuestionFilter({ pageUrl }: { pageUrl: string }) {
  const { t } = useTranslation("site.home");
  const runtime = useGooseRuntime();
  const url = new URL(pageUrl, "https://goose.invalid");
  return (
    <select className="max-w-full rounded-md border bg-background px-2 py-1 text-sm" aria-label={t("qaType")}
      value={url.searchParams.get("qa") || "all"} onChange={event => {
        if (event.target.value === "all") url.searchParams.delete("qa");
        else url.searchParams.set("qa", event.target.value);
        url.searchParams.delete("page");
        url.searchParams.delete("cursor");
        void runtime.navigate(url.pathname + url.search);
      }}>
      {Object.entries(options).map(([value, key]) => <option key={value} value={value}>{t(key)}</option>)}
    </select>
  );
}
