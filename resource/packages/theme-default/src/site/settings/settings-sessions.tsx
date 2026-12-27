import { useEffect, useState } from "react";
import type { AuthSessionPayload } from "@gooseforum/client";
import { Monitor, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import { useGooseRuntime, useLatestRequest } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import { SettingsSectionHeader } from "./settings-section-header";
import { AuthLogSettings } from "./settings-auth-logs";
import { formatIPLocation } from '@gooseforum/client';

export function SessionSettings({
  initialSessions, initialLogs,
  showStatus,
  showError,
}: {
  initialSessions?: AuthSessionPayload[];
  initialLogs?: import("@gooseforum/client").AuthLogPage;
  showStatus(message: string): void;
  showError(message: string): void;
}) {
  const { t } = useTranslation("site.settings");
  const runtime = useGooseRuntime();
  const serverError = useServerErrorMessage();
  const [sessions, setSessions] = useState<AuthSessionPayload[]>(initialSessions ?? []);
  const [loadingSessions, setLoadingSessions] = useState(!initialSessions);
  const [revoking, setRevoking] = useState<number | "others" | null>(null);

  const beginRequest = useLatestRequest();
  useEffect(() => {
    if(initialSessions) return;
    const isCurrent = beginRequest();
    void runtime.api.users.authSessions().then((items) => {
      if (isCurrent()) setSessions(items);
    }).catch((reason) => {
      if (isCurrent()) showError(serverError(reason, t("account.sessionsLoadFailed")));
    }).finally(() => { if (isCurrent()) setLoadingSessions(false); });
      }, [runtime.api.users, serverError, showError, t, beginRequest, initialSessions]);

  async function revoke(id: number | "others") {
    setRevoking(id);
    try {
      if (id === "others") await runtime.api.users.revokeOtherAuthSessions();
      else await runtime.api.users.revokeAuthSession(id);
      setSessions((items) => items.filter((item) => item.current || (id !== "others" && item.id !== id)));
      showStatus(t("account.sessionRevoked"));
    } catch (reason) {
      showError(serverError(reason, t("account.sessionRevokeFailed")));
    } finally { setRevoking(null); }
  }

  return (
    <><section>
      <SettingsSectionHeader
        icon={Monitor}
        title={t("account.sessionsTitle")}
        actions={sessions.some((item) => !item.current) ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="shrink-0"
            disabled={revoking !== null}
            onClick={() => void revoke("others")}
          >
            {t("account.revokeOthers")}
          </Button>
        ) : undefined}
      />
      <div className="p-4">
        {loadingSessions ? <p className="text-sm text-muted-foreground">{t("account.sessionsLoading")}</p> : sessions.length === 0 ? <p className="text-sm text-muted-foreground">{t("account.sessionsEmpty")}</p> : (
          <div className="divide-y border-y">
            {sessions.map((item) => <div key={item.id} className="flex min-w-0 items-center justify-between gap-3 py-3">
              <div className="min-w-0 text-sm">
                <p className="truncate font-medium">{item.userAgent || t("account.unknownDevice")}{item.current && <span className="ml-2 text-primary">{t("account.currentSession")}</span>}</p>
                <p className="text-xs text-muted-foreground">{item.clientIp || t("account.unknownIP")} · {item.oauthProvider || item.authMethod} · {new Date(item.lastSeenAt).toLocaleString(runtime.locale)}</p>
                {item.location && <p className="mt-1 break-words text-xs text-muted-foreground">{formatIPLocation(item.location, runtime.locale)}</p>}
              </div>
              {!item.current && <Button type="button" variant="ghost" size="icon" title={t("account.revokeSession")} aria-label={t("account.revokeSession")} disabled={revoking !== null} onClick={() => void revoke(item.id)}><Trash2 className="size-4" /></Button>}
            </div>)}
          </div>
        )}
      </div>
    </section><AuthLogSettings initial={initialLogs} /></>
  );
}
