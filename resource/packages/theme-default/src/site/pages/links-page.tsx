import {
  LinkIcon,
  SendIcon,
  ShieldCheckIcon,
} from "lucide-react";
import type { LinksPageProps } from "@gooseforum/client";
import { useTranslation } from "react-i18next";
import { FriendLinkCard, FriendLinkGrid } from "@gooseforum/ui/components/friend-link";
import { Badge } from "@gooseforum/ui/components/badge";
import { Button } from "@gooseforum/ui/components/button";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@gooseforum/ui/components/empty";
import { GooseLink } from "@gooseforum/runtime";
import { InfoPanel } from "../layout/info-panel";
import { PageHeader } from "../layout/page-header";

export function LinksPageView({ page }: { page: LinksPageProps }) {
  const { t } = useTranslation("site.links");
  return (
    <div className="pb-12">
      <PageHeader
        compact
        title={t("title")}
        description={t("subtitle")}
        badge={<Badge variant="secondary">{page.totalCount}</Badge>}
      />
      <div className="grid gap-0 lg:gap-5 xl:grid-cols-[minmax(0,1fr)_260px]">
        <div className="flex min-w-0 flex-col gap-0 lg:gap-6">
          {page.groups.map((group) => (
            <section key={group.name} className="flex flex-col gap-0 lg:gap-2.5">
              <div className="flex items-center justify-between gap-3 px-4 py-3 lg:px-0 lg:py-0">
                <h2 className="flex min-w-0 items-center gap-2 text-base font-bold">
                  <span
                    className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-accent text-sm"
                    style={{ color: group.color || undefined }}
                  >
                    {group.emoji || "↗"}
                  </span>
                  <span className="truncate">{group.name}</span>
                </h2>
                <Badge variant="secondary">{group.links.length}</Badge>
              </div>
              <FriendLinkGrid>
                {group.links.map((link, index) => (
                  <FriendLinkCard key={`${link.url}:${index}`} link={link} />
                ))}
              </FriendLinkGrid>
            </section>
          ))}
          {!page.groups.length ? (
            <Empty className="site-panel min-h-56 border bg-background">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <LinkIcon />
                </EmptyMedia>
                <EmptyTitle>{t("emptyTitle")}</EmptyTitle>
                <EmptyDescription>{t("emptyDescription")}</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : null}
        </div>

        <aside className="flex flex-col gap-0 lg:gap-3">
          <InfoPanel
            title={t("applyTitle")}
            action={
              <Button asChild>
                <GooseLink href="/publish">
                  <SendIcon data-icon="inline-start" />
                  {t("applyAction")}
                </GooseLink>
              </Button>
            }
          >
            {t("applyDescription")}
          </InfoPanel>
          <InfoPanel title={t("principlesTitle")}>
            <ul className="flex flex-col gap-2 text-foreground/75">
              {(["healthy", "relevant", "stable"] as const).map((key) => (
                <li key={key} className="flex gap-2">
                  <ShieldCheckIcon
                    width={16}
                    height={16}
                    className="mt-0.5 shrink-0 text-success"
                    aria-hidden="true"
                  />
                  <span>{t(`principles.${key}`)}</span>
                </li>
              ))}
            </ul>
          </InfoPanel>
        </aside>
      </div>
    </div>
  );
}
