import { createContext, useContext, useEffect, useMemo, useState } from "react";
import { useGooseRuntime, useLatestRequest } from "@gooseforum/runtime";
import type { GooseSiteApi } from "@gooseforum/client";

type Status = Awaited<ReturnType<GooseSiteApi["users"]["mfaStatus"]>>;

// Share only within the current settings page, including the first pending request.
export function usePageMFA() {
  const {
    api: { users },
  } = useGooseRuntime();
  return useMemo(() => {
    let request: Promise<Status> | undefined;
    return {
      status: undefined as Status | undefined,
      load() {
        if (!request)
          request = Promise.resolve()
            .then(
              () =>
                users.mfaStatus?.() ?? {
                  enabled: false,
                  available: false,
                  remainingCodes: 0,
                },
            )
            .then((status) => (this.status = status))
            .catch((error) => {
              request = undefined;
              throw error;
            });
        return request;
      },
      invalidate() {
        request = undefined;
        this.status = undefined;
      },
    };
  }, [users]);
}

export const PageMFAContext = createContext<ReturnType<
  typeof usePageMFA
> | null>(null);

export function useMFAEnabled(required = true) {
  const local = usePageMFA();
  const resource = useContext(PageMFAContext) ?? local;
  const [status, setStatus] = useState(resource.status);
  const [error, setError] = useState(false);
  const [retry, setRetry] = useState(0);
  const beginRequest = useLatestRequest();
  useEffect(() => {
    if (!required) return;
    const isCurrent = beginRequest();
    setError(false);
    setStatus(resource.status);
    if (resource.status) return;
    void resource
      .load()
      .then((result) => {
        if (isCurrent()) setStatus(result);
      })
      .catch(() => {
        if (isCurrent()) setError(true);
      });
  }, [resource, required, retry, beginRequest]);
  return {
    enabled: status?.enabled === true,
    ready: !!status,
    status,
    error,
    retry: () => setRetry((n) => n + 1),
    invalidate: resource.invalidate.bind(resource),
  };
}
