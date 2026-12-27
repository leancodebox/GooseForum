import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { GooseAdminApi, StorageOverview } from "@gooseforum/client";
import { StoragePage } from "./storage-page";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const overview: StorageOverview = {
  revision: 13,
  imageConnectionId: "s3-1",
  attachmentConnectionId: "database",
  connections: [
    {
      id: "s3-1",
      name: "Qiniu S3",
      purpose: "image",
      driver: "s3",
      location: {
        endpoint: "s3.ap-southeast-1.qiniucs.com",
        bucket: "emclub-pic",
        region: "ap-southeast-1",
        secure: true,
        pathStyle: false,
      },
      proxyUpload: false,
      configured: {
        accessKey: true,
        secretKey: true,
        sessionToken: false,
        username: false,
        password: false,
      },
      archived: false,
    },
  ],
};

it("sends proxyUpload when saving an S3 connection", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
  const save = vi.fn().mockResolvedValue({ id: "s3-1", revision: 14 });
  const api = {
    storage: {
      overview: vi.fn().mockResolvedValue(overview),
      save,
    },
  } as unknown as GooseAdminApi;

  render(<StoragePage api={api} text={(key) => key} />);
  fireEvent.click(await screen.findByRole("button", { name: "edit" }));
  const proxyUpload = await screen.findByRole("switch", { name: "ProxyUpload" });
  fireEvent.click(proxyUpload);
  fireEvent.click(screen.getByRole("button", { name: "save" }));

  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      "s3-1",
      expect.objectContaining({
        name: "Qiniu S3",
        region: "ap-southeast-1",
        proxyUpload: true,
        clearSessionToken: false,
        revision: 13,
      }),
    ),
  );
});

it("reflects proxyUpload from the storage overview", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
  const api = {
    storage: {
      overview: vi.fn().mockResolvedValue({
        ...overview,
        connections: [
          {
            ...overview.connections[0],
            location: { ...overview.connections[0].location, proxyUpload: true },
          },
        ],
      }),
      save: vi.fn(),
    },
  } as unknown as GooseAdminApi;

  render(<StoragePage api={api} text={(key) => key} />);
  fireEvent.click(await screen.findByRole("button", { name: "edit" }));
  const proxyUpload = await screen.findByRole("switch", { name: "ProxyUpload" });
  expect(proxyUpload.getAttribute("aria-checked")).toBe("true");
});
