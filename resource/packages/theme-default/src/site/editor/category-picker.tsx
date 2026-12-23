import { useId, useState } from "react";
import type { PublishCategoryPayload } from "@gooseforum/client";
import { Check, ChevronDown, Crown, Lock, Search } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import { Input } from "@gooseforum/ui/components/input";
import { Popover, PopoverContent, PopoverTrigger } from "@gooseforum/ui/components/popover";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@gooseforum/ui/components/sheet";
import { cn } from "@gooseforum/ui/lib/utils";

export function CategoryPicker({ categories, ids, invalid, disabled, onChoose, onPromote }: {
  categories: PublishCategoryPayload[];
  ids: number[];
  invalid: boolean;
  disabled(category: PublishCategoryPayload): boolean;
  onChoose(category: PublishCategoryPayload): void;
  onPromote(id: number): void;
}) {
  const { t } = useTranslation("site.publish");
  const [query, setQuery] = useState("");
  const errorId = useId();
  const selectedCategories = ids.map(id => categories.find(item => item.id === id)).filter(item => item !== undefined);
  const main = selectedCategories[0];
  const filtered = categories.filter(item => item.name.toLowerCase().includes(query.trim().toLowerCase()));
  const trigger = (className: string) => (
    <Button type="button" variant="ghost" aria-invalid={invalid} aria-describedby={invalid ? errorId : undefined}
      className={cn("min-w-0 shrink gap-1.5 px-2 text-sm font-semibold sm:gap-3", className)}>
      {main ? selectedCategories.map((category, index) => (
        <span key={category.id} title={category.name}
          className={cn("flex min-w-0 items-center gap-1.5", index > 0 && "font-normal max-sm:hidden")}>
          <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: category.color }} />
          <span className="truncate">{category.name}</span>
        </span>
      )) : <span className="truncate">{t("selectCategory")}</span>}
      {ids.length > 1 && <span className="shrink-0 text-xs text-muted-foreground sm:hidden">+{ids.length - 1}</span>}
      <ChevronDown className="text-muted-foreground" />
    </Button>
  );
  const list = (
    <>
      <div className="relative mx-2 mt-2">
        <Search className="absolute top-2 left-2 size-4 text-muted-foreground" />
        <Input type="search" className="pl-8" aria-label={t("searchCategories")} placeholder={t("searchCategories")}
          value={query} onChange={event => setQuery(event.target.value)} />
      </div>
      <div className="min-h-0 overflow-y-auto overscroll-contain px-2 py-1">
        {!filtered.length && <p className="p-3 text-sm text-muted-foreground">{t("noCategoriesFound")}</p>}
        {filtered.map(category => {
          const selected = ids.includes(category.id);
          return (
            <div key={category.id} className={cn("flex items-center rounded-md", selected && "bg-muted")}>
              <Button type="button" variant="ghost" className="h-10 min-w-0 flex-1 justify-start sm:h-9"
                aria-pressed={selected} disabled={disabled(category)} onClick={() => onChoose(category)}
                title={category.isRestricted ? t("restrictedCategorySingleHint") : category.name}>
                <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: category.color }} />
                <span className="truncate">{category.name}</span>
                {category.isRestricted && <Lock />}
                {selected && <Check className="ml-auto text-primary" />}
              </Button>
              {selected && (main?.id === category.id
                ? <span className="px-2 text-xs text-primary">{t("mainCategoryBadge")}</span>
                : <Button type="button" variant="ghost" size="icon-sm" className="mx-1" title={t("makeMain")}
                    aria-label={t("makeMain") + ": " + category.name} onClick={() => onPromote(category.id)}><Crown /></Button>)}
            </div>
          );
        })}
      </div>
      <div className="flex justify-between gap-2 border-t px-4 py-3 text-xs text-muted-foreground">
        <span>{main?.isRestricted ? t("restrictedCategorySingleHint") : t("maxCategories")} {main?.isQuestion && t("questionCategoryHint")}</span>
        <span className="shrink-0 tabular-nums">{ids.length} / {main?.isRestricted ? 1 : 3}</span>
      </div>
    </>
  );
  return (
    <div className="flex min-w-0 items-center max-sm:flex-wrap">
      <span className="mr-1 shrink-0 text-sm text-muted-foreground max-sm:hidden">{t("publishTo")}</span>
      <Popover onOpenChange={() => setQuery("")}>
        <PopoverTrigger asChild>{trigger("max-sm:hidden")}</PopoverTrigger>
        <PopoverContent align="start" className="flex max-h-[min(26rem,60dvh)] w-80 flex-col gap-1 p-0">{list}</PopoverContent>
      </Popover>
      <Sheet onOpenChange={() => setQuery("")}>
        <SheetTrigger asChild>{trigger("sm:hidden")}</SheetTrigger>
        <SheetContent side="bottom" aria-describedby={undefined} onOpenAutoFocus={event => event.preventDefault()}
          className="max-h-[75dvh] gap-1 rounded-t-xl pb-[env(safe-area-inset-bottom)]">
          <SheetTitle className="px-4 pt-4 text-sm">{t("selectCategory")}</SheetTitle>
          {list}
        </SheetContent>
      </Sheet>
      {invalid && (
        <span id={errorId} role="alert" className="px-2 text-xs text-destructive max-sm:w-full max-sm:pt-1 sm:text-sm">
          {t("validation.categoryRequired")}
        </span>
      )}
    </div>
  );
}
