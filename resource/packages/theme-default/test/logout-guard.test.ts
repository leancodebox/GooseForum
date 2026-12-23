import { expect, it, vi } from "vitest";
import type { GooseSiteApi } from "@gooseforum/client";
import { logout, registerLogoutGuard } from "@gooseforum/runtime/account";

it("keeps the first editor protected when a second editor cancels or logout fails", async () => {
  const release = vi.fn();
  const redirect = vi.fn();
  const request = vi.fn().mockRejectedValue(new Error("offline"));
  const api = { auth: { logout: request } } as unknown as GooseSiteApi;
  const removeFirst = registerLogoutGuard({ check: async () => true, onLogout: release });
  const removeSecond = registerLogoutGuard({ check: () => false, onLogout: release });
  try {
    await logout(api, 1, redirect);
    expect(request).not.toHaveBeenCalled();
    removeSecond();
    await expect(logout(api, 1, redirect)).rejects.toThrow("offline");
    expect(release).not.toHaveBeenCalled();
    expect(redirect).not.toHaveBeenCalled();
  } finally {
    removeSecond();
    removeFirst();
  }
});
