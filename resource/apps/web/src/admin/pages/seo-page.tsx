import { useEffect, useState } from "react";
import {
  ArrowRight,
  Check,
  CircleHelp,
  Copy,
  ExternalLink,
  Globe,
  Info,
  Send,
} from "lucide-react";
import type { GooseAdminApi, SEOSettings } from "@gooseforum/client";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@gooseforum/ui/components/alert";
import { Badge } from "@gooseforum/ui/components/badge";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
  FieldTitle,
} from "@gooseforum/ui/components/field";
import { Button } from "@gooseforum/ui/components/button";
import { Switch } from "@gooseforum/ui/components/switch";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { AdminPage } from "../components/admin-page";
import type { AdminTextKey } from "../i18n";
import { errorMessage } from "../error-message";
import { useAdminPageLoadError } from "../page-ready";

export default function SEOPage({
  api,
  text,
}: {
  api: GooseAdminApi;
  text: (key: AdminTextKey) => string;
}) {
  const [data, setData] = useState<SEOSettings>();
  const [pending, setPending] = useState<"saving" | "testing" | null>(null);
  const [loading, setLoading] = useState(true);
  const [copied, setCopied] = useState("");
  useEffect(() => {
    if (!copied) return;
    const timeout = setTimeout(() => setCopied(""), 1600);
    return () => clearTimeout(timeout);
  }, [copied]);

  const report = useAdminPageLoadError(loading, toast.error);
  useEffect(() => {
    let active = true;
    api.settings
      .seo()
      .then((v) => {
        if (active) setData(v);
      })
      .catch((e) => {
        if (active) report(errorMessage(e, text("loadFailed")));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [api, report, text]);

  async function toggle(enabled: boolean) {
    setPending("saving");
    try {
      await api.settings.saveSEO(enabled);
      setData((v) => v && { ...v, enabled });
    } catch (e) {
      toast.error(errorMessage(e, text("saveFailed")));
    } finally {
      setPending(null);
    }
  }

  async function test() {
    setPending("testing");
    try {
      const last = await api.settings.testIndexNow();
      setData((v) => v && { ...v, last });
    } catch (e) {
      toast.error(errorMessage(e, text("seoFailed")));
    } finally {
      setPending(null);
    }
  }

  if (loading) return <Spinner />;
  if (!data) return <p>{text("loadFailed")}</p>;
  const { enabled, last, siteUrl, siteStatus } = data;
  const accepted = last && [200, 202].includes(last.status);
  const busy = pending !== null;
  const issue =
    siteStatus === "missing"
      ? "seoUrl"
      : siteStatus === "path"
        ? "seoPath"
        : "seoInvalid";

  function resource(label: string, path: string) {
    const url = siteUrl + path;
    return (
      <Field>
        <FieldTitle>{label}</FieldTitle>
        <div className="flex min-w-0 items-center gap-2">
          <code className="min-w-0 flex-1 select-all break-all rounded-lg border bg-muted/20 px-2.5 py-2 font-mono text-xs">
            {url}
          </code>
          <Button asChild variant="outline" size="icon">
            <a
              href={url}
              target="_blank"
              rel="noreferrer"
              title={text("read")}
              aria-label={text("read") + " " + label}
            >
              <ExternalLink />
            </a>
          </Button>
          <Button
            variant="outline"
            size="icon"
            disabled={!siteUrl}
            title={text("seoCopy")}
            aria-label={text("seoCopy") + " " + label}
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(url);
                setCopied(url);
              } catch {
                toast.error(text("seoCopyFailed"));
              }
            }}
          >
            {copied === url ? <Check /> : <Copy />}
          </Button>
        </div>
      </Field>
    );
  }

  return (
    <AdminPage spacing="relaxed">
      <h2 className="text-lg font-semibold">{text("seo")}</h2>
      <FieldSet className="min-w-0">
        <FieldLegend className="flex items-center gap-2 border-b pb-2">
          <Globe className="size-4" />
          {text("seoResources")}
        </FieldLegend>
        <FieldGroup>
          {resource("Robots.txt", "/robots.txt")}
          {resource("Sitemap", "/sitemap.xml")}
          {resource("RSS", "/rss.xml")}
        </FieldGroup>
      </FieldSet>
      <FieldSet className="min-w-0">
        <FieldLegend className="flex items-center gap-2 border-b pb-2">
          <Send className="size-4" />
          IndexNow
          <a
            className="text-muted-foreground hover:text-foreground"
            href="https://www.indexnow.org/documentation"
            target="_blank"
            rel="noreferrer"
            title={text("aboutDocs")}
            aria-label={"IndexNow " + text("aboutDocs")}
          >
            <CircleHelp className="size-4" />
          </a>
          {enabled && !siteUrl && (
            <Badge variant="secondary">{text("seoPaused")}</Badge>
          )}
        </FieldLegend>
        <Field orientation="horizontal">
          <FieldContent>
            <FieldLabel htmlFor="indexnow-enabled">
              {text("seoEnable")}
            </FieldLabel>
            <FieldDescription id="indexnow-description">
              {text("seoHint")}
            </FieldDescription>
          </FieldContent>
          <Switch
            id="indexnow-enabled"
            aria-describedby={
              siteUrl
                ? "indexnow-description"
                : "indexnow-description indexnow-issue"
            }
            checked={enabled}
            disabled={busy || (!enabled && !siteUrl)}
            onCheckedChange={toggle}
          />
        </Field>
        {!siteUrl && (
          <Alert role="status" id="indexnow-issue">
            <Info />
            <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
              <div className="min-w-0 flex-1 basis-80">
                <AlertTitle>{text(issue)}</AlertTitle>
                <AlertDescription>{text("seoGuide")}</AlertDescription>
              </div>
              <Button variant="outline" size="sm" asChild>
                <a href="/admin/settings/site-info">
                  {text("seoConfigure")}
                  <ArrowRight />
                </a>
              </Button>
            </div>
          </Alert>
        )}
        {enabled && siteUrl && (
          <>
            {resource(text("seoKey"), "/indexnow-key.txt")}
            <Field orientation="horizontal" className="flex-wrap">
              <FieldContent aria-live="polite">
                <FieldTitle>{text("seoLast")}</FieldTitle>
                {last ? (
                  <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                    <Badge variant={accepted ? "secondary" : "destructive"}>
                      {text(accepted ? "seoAccepted" : "seoFailed")}{" "}
                      {last.status || ""}
                    </Badge>
                    <time dateTime={last.at}>
                      {new Date(last.at).toLocaleString()}
                    </time>
                  </div>
                ) : (
                  <FieldDescription>{text("seoEmpty")}</FieldDescription>
                )}
              </FieldContent>
              <Button variant="outline" disabled={busy} onClick={test}>
                {pending === "testing" ? <Spinner /> : <Send />}
                {text("seoTest")}
              </Button>
            </Field>
          </>
        )}
      </FieldSet>
    </AdminPage>
  );
}
