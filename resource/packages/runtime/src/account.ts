import type { GooseSiteApi } from "@gooseforum/client";

type LogoutGuard = { check(): boolean | Promise<boolean>; onLogout(): void };
const logoutGuards = new Set<LogoutGuard>();

export function registerLogoutGuard(guard: LogoutGuard) {
  logoutGuards.add(guard);
  return () => { logoutGuards.delete(guard); };
}

export async function logout(api: { auth: Pick<GooseSiteApi["auth"], "logout"> }, userId: number, redirect: () => void) {
  if (!window.dispatchEvent(new Event("goose:before-logout", { cancelable: true }))) return;
  const guards = [...logoutGuards];
  for (const guard of guards) if (!(await guard.check())) return;
  await api.auth.logout();
  const { clearAccountDrafts, draftOwner } = await import("./local-draft-store");
  await clearAccountDrafts(draftOwner(userId));
  // A cancelled guard or failed request must leave all editors protected.
  for (const guard of guards) if (logoutGuards.has(guard)) guard.onLogout();
  redirect();
}
