import { useAdminPageReady } from '../page-ready'
import { AdminPage } from '../components/admin-page'
import { useLatestRequest } from '@gooseforum/runtime'
import { lazy, Suspense, useEffect, useState } from "react";
import type {
  DailyTraffic,
  GithubRelease,
  GooseAdminApi,
  ServerVersion,
  SiteStatistics,
} from "@gooseforum/client";
import { Badge } from "@gooseforum/ui/components/badge";
import { Button } from "@gooseforum/ui/components/button";
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@gooseforum/ui/components/card";
import { Skeleton } from "@gooseforum/ui/components/skeleton";
import {
  Code2,
  ExternalLink,
  FileText,
  Link,
  MessageSquare,
  Tag,
  Users,
} from "lucide-react";
import type { DashboardTextKey } from "../dashboard-i18n";
const TrafficOverview = lazy(() =>
  import("../components/traffic-overview").then((module) => ({
    default: module.TrafficOverview,
  })),
);
type Text = (k: DashboardTextKey) => string;
const date = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
export default function DashboardPage({
  api,
  text,
  locale,
}: {
  api: GooseAdminApi;
  text: Text;
  locale: string;
}) {
  const [stats, setStats] = useState<SiteStatistics>();
  const [traffic, setTraffic] = useState<DailyTraffic[]>([]);
  const [version, setVersion] = useState<ServerVersion>();
  const [releases, setReleases] = useState<GithubRelease[]>([]);
  const [statsError, setStatsError] = useState("");
  const [statsLoading, setStatsLoading] = useState(true);
  useAdminPageReady(statsLoading, statsError)
  const [trafficLoading, setTrafficLoading] = useState(true);
  const [releasesLoading, setReleasesLoading] = useState(true);
  const [range, setRange] = useState(() => {
    const d = new Date();
    d.setDate(d.getDate() - 6);
    return { start: date(d), end: date(new Date()) };
  });
  const beginDashboardRequest = useLatestRequest();
  const beginTrafficRequest = useLatestRequest();
  useEffect(() => {
    const isCurrent = beginDashboardRequest();
    void api.dashboard
      .statistics()
      .then((value) => {
        if (isCurrent()) setStats(value);
      })
      .catch((reason) => { if (isCurrent()) setStatsError(String(reason)) })
      .finally(() => {
        if (isCurrent()) setStatsLoading(false);
      });
    void api.dashboard
      .version()
      .then((value) => {
        if (isCurrent()) setVersion(value);
      })
      .catch(() => undefined);
    void api.dashboard
      .releases()
      .then((value) => {
        if (isCurrent()) setReleases(value);
      })
      .catch(() => undefined)
      .finally(() => {
        if (isCurrent()) setReleasesLoading(false);
      });
  }, [api, beginDashboardRequest]);
  useEffect(() => {
    const isCurrent = beginTrafficRequest();
    void Promise.resolve().then(() => {
      if (!isCurrent()) return undefined;
      setTrafficLoading(true);
      return api.dashboard.traffic(range.start, range.end);
    })
      .then((value) => {
        if (isCurrent() && value) setTraffic(value);
      })
      .catch(() => {
        if (isCurrent()) setTraffic([]);
      })
      .finally(() => {
        if (isCurrent()) setTrafficLoading(false);
      });
  }, [api, range.end, range.start, beginTrafficRequest]);
  const cards = [
    {
      label: text("users"),
      value: stats?.userCount,
      delta: stats?.userMonthCount,
      icon: Users,
    },
    {
      label: text("topics"),
      value: stats?.topicMaxId,
      delta: stats?.topicMonthCount,
      icon: FileText,
    },
    { label: text("posts"), value: stats?.postMaxId, icon: MessageSquare },
    { label: text("links"), value: stats?.linksCount, icon: Link },
  ];
  return (
    <AdminPage spacing="relaxed">
      <header className="flex items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">{text("title")}</h2>
          <p className="text-xs text-muted-foreground">{text("description")}</p>
        </div>
        <div className="flex items-center gap-1.5 rounded-md border bg-muted/30 px-2 py-1 text-sm">
          <span className="size-1.5 rounded-full bg-success" />
          <strong>{version?.version || "dev"}</strong>
          {version ? (
            <Badge variant="secondary">{mode(version.mode, text)}</Badge>
          ) : null}
          {version?.commit ? (
            <span className="text-xs text-muted-foreground">
              #{version.commit.slice(0, 7)}
            </span>
          ) : null}
        </div>
      </header>
      <div className="grid grid-cols-2 gap-2 sm:gap-3 xl:grid-cols-4">
        {cards.map(({ label, value, delta, icon: Icon }) => (
          <Card key={label} className="min-h-20 py-3">
            <CardHeader className="gap-1 px-3 sm:px-4">
              <CardDescription className="flex items-center gap-2 font-medium">
                <Icon className="size-4 shrink-0" />
                {label}
              </CardDescription>
              <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                <CardTitle className="text-2xl tabular-nums">
                  {statsLoading || value === undefined
                    ? "…"
                    : value.toLocaleString(locale)}
                </CardTitle>
                {delta !== undefined ? (
                  <Badge variant="outline">+{delta}</Badge>
                ) : null}
              </div>
            </CardHeader>
          </Card>
        ))}
      </div>
      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
        <Suspense fallback={<TrafficOverviewSkeleton />}>
          <TrafficOverview
            data={traffic}
            loading={trafficLoading}
            range={range}
            locale={locale}
            text={text}
            onRangeChange={setRange}
          />
        </Suspense>
        <section className="min-w-0 self-start overflow-hidden rounded-xl border bg-card text-card-foreground xl:self-stretch">
          <div className="flex items-start justify-between border-b p-4">
            <div>
              <h3 className="flex items-center gap-2 font-semibold">
                <Code2 className="size-4" />
                {text("releases")}
              </h3>
              <p className="text-sm text-muted-foreground">{text("version")}</p>
            </div>
            <Button asChild variant="ghost" size="sm">
              <a
                href="https://github.com/leancodebox/GooseForum/releases"
                target="_blank"
                rel="noreferrer"
              >
                {text("viewAll")}
                <ExternalLink data-icon="inline-end" />
              </a>
            </Button>
          </div>
          <div className="max-h-96 divide-y overflow-y-auto overscroll-contain" tabIndex={0} aria-label={text("releases")}>
            {releases.length ? (
              releases.map((release) => (
                <a
                  key={release.id}
                  href={release.html_url}
                  target="_blank"
                  rel="noreferrer"
                  className="group flex items-center gap-3 p-3 hover:bg-muted/40"
                >
                  <Tag className="size-4 text-muted-foreground" />
                  <div className="min-w-0 flex-1">
                    <div className="font-semibold">{release.tag_name}</div>
                    <p className="truncate text-xs text-muted-foreground">
                      {release.body || "—"}
                    </p>
                  </div>
                  <span className="text-xs text-muted-foreground">
                    {new Date(release.published_at).toLocaleDateString(locale)}
                  </span>
                </a>
              ))
            ) : (
              <div className="p-8 text-center text-muted-foreground">
                {releasesLoading ? text("loading") : text("empty")}
              </div>
            )}
          </div>
        </section>
      </div>
    </AdminPage>
  );
}

function TrafficOverviewSkeleton() {
  return (
    <Card className="h-[430px] gap-4 overflow-hidden p-5 sm:h-[464px]">
      <Skeleton className="h-6 w-40" />
      <Skeleton className="h-10 w-full" />
      <Skeleton className="min-h-0 flex-1 w-full" />
    </Card>
  );
}

function mode(v: string, t: Text) {
  return t(
    (["release", "snapshot", "development", "custom"].includes(v)
      ? v
      : "custom") as DashboardTextKey,
  );
}
