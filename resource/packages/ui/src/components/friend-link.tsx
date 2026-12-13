import type { ReactNode } from "react";
import { ExternalLinkIcon, LinkIcon } from "lucide-react";

export function FriendLinkGrid({ children }: { children: ReactNode }) {
  return <div className="grid grid-cols-1 gap-0 lg:gap-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">{children}</div>;
}

export function FriendLinkCard({ link }: {
  link: { name: string; url: string; desc?: string; logoUrl?: string };
}) {
  return (
    <a
      href={link.url}
      title={link.name}
      target="_blank"
      rel="noopener noreferrer"
      className="group block min-w-0 border-b bg-background px-4 py-3 lg:rounded-xl lg:border lg:p-2 transition-colors hover:border-primary/30 hover:bg-primary/5"
    >
      <div className="flex items-center gap-2">
        <div className="flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-lg border bg-muted">
          {link.logoUrl ? (
            <img
              src={link.logoUrl}
              alt=""
              className="size-full object-cover"
              loading="lazy"
            />
          ) : (
            <LinkIcon
              width={16}
              height={16}
              className="text-muted-foreground"
              aria-hidden="true"
            />
          )}
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-1.5">
            <h3 className="truncate text-[13px] font-semibold group-hover:text-primary">
              {link.name}
            </h3>
            <ExternalLinkIcon
              width={12}
              height={12}
              className="shrink-0 text-muted-foreground group-hover:text-primary"
              aria-hidden="true"
            />
          </div>
          <p className="mt-0.5 truncate text-[11px] leading-4 text-muted-foreground">
            {link.desc || link.url}
          </p>
        </div>
      </div>
    </a>
  );
}
