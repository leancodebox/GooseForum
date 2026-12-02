import { useCallback, useSyncExternalStore } from "react";

const recentActivityWindow = 5 * 60_000;

export function useUserActivity(isOnline?: boolean, lastActiveTime?: string) {
  const timestamp = Date.parse(lastActiveTime ?? "");
  // An unrecorded Go time is serialized as year 0001.
  const hasActivity = timestamp > 0;
  const deadline = isOnline && hasActivity ? timestamp + recentActivityWindow : 0;
  const subscribe = useCallback((notify: () => void) => {
    const remaining = deadline - Date.now();
    if (remaining <= 0) return () => {};
    const timer = setTimeout(notify, remaining);
    return () => clearTimeout(timer);
  }, [deadline]);
  const recentlyActive = useSyncExternalStore(subscribe, () => Date.now() < deadline, () => !!deadline);
  return { hasActivity, recentlyActive };
}
