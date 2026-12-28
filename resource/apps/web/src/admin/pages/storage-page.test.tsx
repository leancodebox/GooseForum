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
      name: "Image storage",
      purpose: "image",
      driver: "s3",
      location: {
        endpoint: "s3.example.com",
        bucket: "test-images",
        region: "ap-southeast-1",
        secure: true,
        pathStyle: false,
      },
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

function setup(connection = overview.connections[0]) {
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
  const storage = {
    overview: vi.fn().mockResolvedValue({ ...overview, connections: [connection] }),
    save: vi.fn().mockResolvedValue({ id: connection.id, revision: 14 }),
    test: vi.fn().mockResolvedValue(true),
  };
  render(<StoragePage api={{ storage } as unknown as GooseAdminApi} text={(key) => key} />);
  return storage;
}

it("defaults new image connections to server uploads", async () => {
  setup();
  fireEvent.click(await screen.findByRole("button", { name: "addConnection" }));
  const choice = await screen.findByRole("combobox", { name: /uploadMode/ });
  expect(choice.textContent).toContain("proxyUpload");
});

it.each(["proxy", "direct"] as const)("preserves %s when editing and saving a connection", async (uploadMode) => {
  const { save } = setup({ ...overview.connections[0], uploadMode });
  fireEvent.click(await screen.findByRole("button", { name: "edit" }));
  const choice = await screen.findByRole("combobox", { name: /uploadMode/ });
  expect(choice.textContent).toContain(uploadMode === "proxy" ? "proxyUpload" : "directUpload");
  fireEvent.click(screen.getByRole("button", { name: "save" }));
  await waitFor(() => expect(save).toHaveBeenCalledWith("s3-1", expect.objectContaining({
    uploadMode, revision: 13, name: "Image storage", region: "ap-southeast-1",
  })));
});

it("hides the image upload method for private attachments", async () => {
  setup({ ...overview.connections[0], purpose: "attachment" });
  fireEvent.click(await screen.findByRole("button", { name: "edit" }));
  await screen.findByText("privateLocation");
  expect(screen.queryByText("uploadMode")).toBeNull();
});

it("requests a browser test for legacy direct connections and explains failures", async () => {
  const { test } = setup();
  test.mockResolvedValue(false);
  fireEvent.click(await screen.findByRole("button", { name: "testConnection" }));
  await screen.findByText("directProbeFailed");
  expect(test).toHaveBeenCalledWith("s3-1", true);
});
