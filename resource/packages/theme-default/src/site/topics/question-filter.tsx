import { ChevronDown } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useGooseRuntime } from "@gooseforum/runtime";

const options = { all: "qaAll", discussion: "qaDiscussion", question: "qaQuestion", unsolved: "qaUnsolved", solved: "qaSolved" } as const;

export function QuestionFilter({ pageUrl }: { pageUrl: string }) {
  const { t } = useTranslation("site.home");
  const runtime = useGooseRuntime();
  const url = new URL(pageUrl, "https://goose.invalid");
  return (
    <span className="relative inline-flex max-w-full items-center">
      <select className="block max-w-full appearance-none rounded-md border bg-background py-1 ps-2 pe-7 text-sm" aria-label={t("qaType")}
        value={url.searchParams.get("qa") || "all"} onChange={event => {
          if (event.target.value === "all") url.searchParams.delete("qa");
          else url.searchParams.set("qa", event.target.value);
          url.searchParams.delete("page");
          url.searchParams.delete("cursor");
          void runtime.navigate(url.pathname + url.search);
        }}>
        {Object.entries(options).map(([value, key]) => <option key={value} value={value}>{t(key)}</option>)}
      </select>
      <ChevronDown aria-hidden="true" className="pointer-events-none absolute end-2 size-3.5 text-muted-foreground" />
    </span>
  );
}
