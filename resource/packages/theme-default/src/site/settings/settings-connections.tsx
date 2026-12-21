import { useEffect, useState } from "react";
import type {
  OIDCGrantPayload,
  OAuthBindingsPayload,
} from "@gooseforum/client";
import {
  AppWindow,
  CircleCheck,
  KeyRound,
  Link2,
  RefreshCw,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { siGithub, siGoogle, siDiscord } from "simple-icons";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogContent,
  DialogFooter,
} from "@gooseforum/ui/components/dialog";
import { Badge } from "@gooseforum/ui/components/badge";
import { Alert, AlertDescription } from "@gooseforum/ui/components/alert";
import { Button } from "@gooseforum/ui/components/button";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@gooseforum/ui/components/empty";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { useGooseRuntime, useLatestRequest } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import { SettingsSectionHeader } from "./settings-section-header";
import { useMFAEnabled } from "./use-mfa-enabled";
import { Input } from "@gooseforum/ui/components/input";
import { Field, FieldLabel } from "@gooseforum/ui/components/field";

function ProviderLogo({ id }: { id: string }) {
  const icon =
    id === "github"
      ? siGithub
      : id === "google"
        ? siGoogle
        : id === "discord"
          ? siDiscord
          : null;
  return icon ? (
    <svg
      className="size-7 shrink-0"
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill={icon === siGithub ? "currentColor" : "#" + icon.hex}
    >
      <path d={icon.path} />
    </svg>
  ) : (
    <KeyRound className="size-7 shrink-0 text-muted-foreground" />
  );
}

export function ConnectionsSettings({
  section,
  initialBindings,
  initialGrants,
  showStatus,
  showError,
}: {
  section: "binding" | "applications";
  initialBindings?: OAuthBindingsPayload;
  initialGrants?: OIDCGrantPayload[];
  showStatus(message: string): void;
  showError(message: string): void;
}) {
  const { t } = useTranslation("site.settings");
  const runtime = useGooseRuntime();
  const serverError = useServerErrorMessage();
  const [bindings, setBindings] = useState<OAuthBindingsPayload>(
    initialBindings ?? [],
  );
  const [grants, setGrants] = useState<OIDCGrantPayload[]>(initialGrants ?? []);
  const [loadingBindings, setLoadingBindings] = useState(!initialBindings);
  const [loadingGrants, setLoadingGrants] = useState(!initialGrants);
  const [action, setAction] = useState("");
  const [providerDialog, setProviderDialog] =
    useState<OAuthBindingsPayload[number]>();
  const [grantDialog, setGrantDialog] = useState<OIDCGrantPayload>();
  const [failure, setFailure] = useState("");
  function closeDialog() {
    setProviderDialog(undefined);
    setGrantDialog(undefined);
    setFailure("");
    setMfaCode("");
  }
  const {
    enabled: mfaEnabled,
    ready: mfaReady,
    error: mfaError,
    retry: retryMfa,
  } = useMFAEnabled(section === "binding");
  const [mfaCode, setMfaCode] = useState("");

  const beginRequest = useLatestRequest();
  useEffect(() => {
    const isCurrent = beginRequest();
    if (section === "binding" && !initialBindings)
      void runtime.api.users
        .oauthBindings()
        .then((items) => {
          if (isCurrent()) setBindings(items);
        })
        .catch((reason) => {
          if (isCurrent()) showError(serverError(reason, t("errors.bindings")));
        })
        .finally(() => {
          if (isCurrent()) setLoadingBindings(false);
        });
    if (section === "applications" && !initialGrants)
      void runtime.api.users
        .oidcGrants()
        .then((items) => {
          if (isCurrent()) setGrants(items);
        })
        .catch((reason) => {
          if (isCurrent())
            showError(serverError(reason, t("errors.applications")));
        })
        .finally(() => {
          if (isCurrent()) setLoadingGrants(false);
        });
  }, [
    runtime.api.users,
    serverError,
    showError,
    t,
    beginRequest,
    section,
    initialBindings,
    initialGrants,
  ]);

  async function refreshBindings() {
    setLoadingBindings(true);
    try {
      setBindings(await runtime.api.users.oauthBindings());
    } catch (reason) {
      showError(serverError(reason, t("errors.bindings")));
    } finally {
      setLoadingBindings(false);
    }
  }

  async function toggleBinding(provider: OAuthBindingsPayload[number]) {
    if (
      action ||
      loadingBindings ||
      !mfaReady ||
      (mfaEnabled && !mfaCode.trim())
    )
      return;
    if (!provider.enabled && !provider.bound) return;
    setFailure("");
    setAction(provider.key);
    try {
      if (!provider.bound) {
        const result = await runtime.api.users.prepareOAuthBind(
          provider.key,
          mfaCode.trim(),
        );
        setMfaCode("");
        runtime.redirect(result.redirect);
        return;
      }
      if (mfaEnabled)
        await runtime.api.users.unbindOAuth(provider.key, mfaCode);
      else await runtime.api.users.unbindOAuth(provider.key);
      closeDialog();
      setBindings((items) =>
        items.map((item) =>
          item.key === provider.key
            ? { ...item, bound: false, boundAt: undefined }
            : item,
        ),
      );
      showStatus(t("status.bindingDisconnected"));
    } catch (reason) {
      const message = serverError(
        reason,
        t(provider.bound ? "errors.unbind" : "errors.bindings"),
      );
      if (providerDialog) setFailure(message);
      else showError(message);
    } finally {
      setAction("");
    }
  }

  async function revoke(grant: OIDCGrantPayload) {
    setFailure("");
    setAction(grant.clientId);
    try {
      await runtime.api.users.revokeOIDCGrant(grant.clientId);
      setGrants((items) =>
        items.filter((item) => item.clientId !== grant.clientId),
      );
      closeDialog();
      showStatus(t("status.applicationRevoked"));
    } catch (reason) {
      setFailure(serverError(reason, t("errors.revoke")));
    } finally {
      setAction("");
    }
  }

  const busy = Boolean(action);
  const bindingLabel = providerDialog?.bound
    ? t("binding.disconnect")
    : t("binding.connect");
  const dialog = (providerDialog || grantDialog) && (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) closeDialog();
      }}
    >
      <DialogContent showCloseButton={false} className="sm:max-w-sm">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (busy) return;
            if (providerDialog) void toggleBinding(providerDialog);
            else if (grantDialog) void revoke(grantDialog);
          }}
        >
          <DialogHeader>
            <DialogTitle>
              {grantDialog ? t("applications.revoke") : bindingLabel}
            </DialogTitle>
            <DialogDescription className="wrap-anywhere">
              {grantDialog
                ? t("applications.confirm", { name: grantDialog.name })
                : providerDialog?.bound
                  ? t("binding.confirm", { name: providerDialog.displayName })
                  : providerDialog?.displayName}
            </DialogDescription>
          </DialogHeader>
          {providerDialog && mfaEnabled && (
            <Field>
              <FieldLabel htmlFor="binding-mfa-code">
                {t("mfa.code")}
              </FieldLabel>
              <Input
                id="binding-mfa-code"
                autoComplete="one-time-code"
                maxLength={64}
                disabled={busy}
                value={mfaCode}
                onChange={(event) => setMfaCode(event.target.value)}
              />
            </Field>
          )}
          {failure && (
            <p role="alert" className="text-sm text-destructive">
              {failure}
            </p>
          )}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={closeDialog}
            >
              {t("cancel")}
            </Button>
            <Button
              type="submit"
              variant={
                grantDialog || providerDialog?.bound ? "destructive" : "default"
              }
              disabled={
                busy || Boolean(providerDialog && mfaEnabled && !mfaCode.trim())
              }
            >
              {busy && <Spinner />}
              {grantDialog ? t("applications.confirmRevoke") : bindingLabel}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );

  if (section === "binding") {
    return (
      <section>
        <SettingsSectionHeader
          icon={KeyRound}
          title={t("binding.title")}
          actions={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              title={t("binding.refresh")}
              aria-label={t("binding.refresh")}
              disabled={loadingBindings || Boolean(action)}
              onClick={() => void refreshBindings()}
            >
              <RefreshCw />
            </Button>
          }
        />
        {loadingBindings ? (
          <Loading label={t("binding.loading")} />
        ) : (
          <div className="divide-y px-4">
            {mfaError && (
              <Alert>
                <AlertDescription className="flex flex-wrap items-center gap-2">
                  <span className="flex-1">{t("mfa.statusFailed")}</span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={retryMfa}
                  >
                    <RefreshCw />
                    {t("mfa.retry")}
                  </Button>
                </AlertDescription>
              </Alert>
            )}
            {bindings.map((provider) => (
              <article
                key={provider.key}
                className="flex items-center gap-3 py-4"
              >
                <ProviderLogo id={provider.key} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <h3 className="font-semibold wrap-anywhere">
                      {provider.displayName}
                    </h3>
                    {provider.bound && (
                      <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-700 dark:text-emerald-400">
                        <CircleCheck className="size-3.5" />
                        {t("binding.connected")}
                      </span>
                    )}
                  </div>
                  {!provider.enabled ? (
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t("binding.siteUnsupported")}
                    </p>
                  ) : provider.bound ? (
                    provider.boundAt && (
                      <p className="mt-1 text-xs text-muted-foreground">
                        {t("binding.boundAt", {
                          date: new Date(provider.boundAt).toLocaleDateString(),
                        })}
                      </p>
                    )
                  ) : (
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t("binding.disconnected")}
                    </p>
                  )}
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant={provider.bound ? "outline" : "ghost"}
                  className={
                    provider.bound
                      ? ""
                      : "bg-primary/10 text-primary hover:bg-primary/15 hover:text-primary"
                  }
                  disabled={
                    Boolean(action) ||
                    !mfaReady ||
                    (!provider.enabled && !provider.bound)
                  }
                  onClick={() => {
                    if (provider.bound || mfaEnabled)
                      setProviderDialog(provider);
                    else void toggleBinding(provider);
                  }}
                >
                  {action === provider.key ? (
                    <Spinner data-icon="inline-start" />
                  ) : !provider.bound && provider.enabled ? (
                    <Link2 data-icon="inline-start" />
                  ) : null}
                  {!provider.enabled && !provider.bound
                    ? t("binding.unsupported")
                    : provider.bound
                      ? t("binding.disconnect")
                      : t("binding.connect")}
                </Button>
              </article>
            ))}
          </div>
        )}
        {dialog}
      </section>
    );
  }

  return (
    <section>
      <SettingsSectionHeader
        icon={AppWindow}
        title={t("applications.title")}
        description={t("applications.description")}
        actions={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            title={t("binding.refresh")}
            aria-label={t("binding.refresh")}
            disabled={loadingGrants || Boolean(action)}
            onClick={async () => {
              setLoadingGrants(true);
              try {
                setGrants(await runtime.api.users.oidcGrants());
              } catch (reason) {
                showError(serverError(reason, t("errors.applications")));
              } finally {
                setLoadingGrants(false);
              }
            }}
          >
            <RefreshCw />
          </Button>
        }
      />
      {loadingGrants ? (
        <Loading label={t("applications.loading")} />
      ) : grants.length ? (
        <div className="divide-y px-4">
          {grants.map((grant) => (
            <article
              key={grant.clientId}
              className="flex items-center gap-3 py-4"
            >
              <AppWindow className="size-7 shrink-0 text-muted-foreground" />
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="font-semibold wrap-anywhere">{grant.name}</h3>
                  {!grant.enabled ? (
                    <Badge variant="secondary">
                      {t("applications.disabled")}
                    </Badge>
                  ) : null}
                </div>
                <p className="mt-1 truncate font-mono text-xs text-muted-foreground">
                  {grant.clientId}
                </p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {grant.scopes.map((scope) => (
                    <Badge
                      key={scope}
                      variant="outline"
                      className="max-w-full truncate font-mono font-normal"
                    >
                      {scope}
                    </Badge>
                  ))}
                </div>
                <p className="mt-2 text-xs text-muted-foreground">
                  {t("applications.grantedAt", {
                    date: new Date(grant.grantedAt).toLocaleDateString(),
                  })}
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => setGrantDialog(grant)}
              >
                {t("applications.revoke")}
              </Button>
            </article>
          ))}
        </div>
      ) : (
        <Empty className="min-h-48 border-0">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <AppWindow />
            </EmptyMedia>
            <EmptyTitle>{t("applications.empty")}</EmptyTitle>
            <EmptyDescription>
              {t("applications.emptyDescription")}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      )}
      {dialog}
    </section>
  );
}

function Loading({ label }: { label: string }) {
  return (
    <div className="flex min-h-40 flex-col items-center justify-center gap-2 text-sm text-muted-foreground">
      <Spinner className="size-5" />
      {label}
    </div>
  );
}
