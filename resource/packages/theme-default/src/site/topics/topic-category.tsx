import { useState } from "react";
import type { TopicCategoryPayload } from "@gooseforum/client";
import { GooseLink } from "@gooseforum/runtime";
import { CategoryIcon } from "@gooseforum/ui/components/category-icon";
import { cn } from "@gooseforum/ui/lib/utils";

export function TopicCategoryLabel({
  category,
  compact = false,
}: {
  category: Pick<TopicCategoryPayload, "name" | "color" | "icon">;
  compact?: boolean;
}) {
  const markerSize = compact ? "size-3" : "size-3.5";

  return (
    <>
      {category.icon ? (
        <CategoryIcon
          icon={category.icon}
          color={category.color || undefined}
          className={cn(
            "overflow-hidden [&_img]:size-full [&_svg]:size-full",
            markerSize,
            compact ? "text-xs" : "text-sm",
          )}
        />
      ) : (
        <span
          aria-hidden="true"
          className={cn("grid shrink-0 place-items-center", markerSize)}
        >
          <span
            className={cn("ms-px justify-self-start rounded-full", compact ? "size-2" : "size-2.5")}
            style={{ backgroundColor: category.color || "currentColor" }}
          />
        </span>
      )}
      <span className={compact ? "max-w-28 truncate" : undefined}>{category.name}</span>
    </>
  );
}

const linkVariants = {
  list: "hidden gap-1.5 rounded-full border px-2.5 py-1 hover:border-primary/40 lg:inline-flex",
  compact: "inline-flex h-5 max-w-28 gap-1 truncate rounded-md px-1.5",
  detail: "inline-flex gap-1.5 rounded-md px-1.5 py-0.5",
};

export function TopicCategoryLink({
  category,
  variant = "list",
}: {
  category: TopicCategoryPayload;
  variant?: keyof typeof linkVariants;
}) {
  const [touchPressed, setTouchPressed] = useState(false);
  const compact = variant === "compact";

  return (
    <GooseLink
      href={category.url}
      data-slot="topic-category-link"
      data-compact={compact || undefined}
      data-touch-pressed={touchPressed || undefined}
      onPointerDown={(event) => {
        if (event.pointerType === "touch") setTouchPressed(true);
      }}
      onPointerUp={() => setTouchPressed(false)}
      onPointerCancel={() => setTouchPressed(false)}
      className={cn(
        "shrink-0 items-center transition-colors",
        "hover:bg-accent hover:text-accent-foreground active:bg-accent active:text-accent-foreground",
        "data-touch-pressed:bg-accent data-touch-pressed:text-accent-foreground data-touch-pressed:transition-none",
        "focus-visible:bg-accent focus-visible:text-accent-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
        variant !== "detail" && "bg-muted text-[11px] font-semibold leading-none",
        linkVariants[variant],
      )}
    >
      <TopicCategoryLabel category={category} compact={compact} />
    </GooseLink>
  );
}
