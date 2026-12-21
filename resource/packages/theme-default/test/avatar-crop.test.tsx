import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, afterEach, expect, it, vi } from "vitest";
import { useAvatarCrop } from "../src/site/settings/use-avatar-crop";
import { AvatarCropDialog } from "../src/site/settings/avatar-crop-dialog";
import { GooseRuntimeProvider, type GooseRuntime } from "@gooseforum/runtime";

const mocks = vi.hoisted(() => ({
  change: vi.fn(),
  destroy: vi.fn(),
  transform: vi.fn(),
  created: vi.fn(),
  toCanvas: vi.fn(),
  canvas: null as HTMLElement | null,
}));
vi.mock("cropperjs", () => ({
  default: class {
    container: HTMLElement;
    selection = Object.assign(new EventTarget(), {
      $change: mocks.change,
      $toCanvas: mocks.toCanvas,
    });
    constructor(image: HTMLElement) {
      this.container = image.parentElement!;
      mocks.canvas = this.container;
      mocks.created();
    }
    getCropperImage() {
      return {
        $ready: async () => {},
        $setTransform: mocks.transform,
        $image: { naturalWidth: 600, naturalHeight: 400 },
      };
    }
    getCropperCanvas() {
      return Object.assign(this.container, {
        getBoundingClientRect: () => ({
          left: 0,
          top: 0,
          width: 300,
          height: this.container.dataset.cover ? 150 : 300,
        }),
      });
    }
    getCropperSelection() {
      return this.selection;
    }
    destroy() {
      mocks.destroy();
    }
  },
}));
beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

it.each([false, true])(
  "opens the crop toolbar without an outer tooltip provider (cover: %s)",
  async (cover) => {
    vi.stubGlobal("URL", {
      createObjectURL: () => "blob:test",
      revokeObjectURL: vi.fn(),
    });
    let crop!: ReturnType<typeof useAvatarCrop>;
    function Fixture() {
      crop = useAvatarCrop({
        initialUrl: "",
        onSuccess: vi.fn(),
        onError: vi.fn(),
        coverUpload: cover ? vi.fn() : undefined,
      });
      return <AvatarCropDialog crop={crop} cover={cover} />;
    }
    render(
      <GooseRuntimeProvider runtime={{ api: {} } as unknown as GooseRuntime}>
        <Fixture />
      </GooseRuntimeProvider>,
    );
    act(() =>
      crop.selectFile(new File(["image"], "photo.png", { type: "image/png" })),
    );
    await waitFor(() => expect(crop.ready).toBe(true));
    expect(screen.getByRole("slider")).toBeTruthy();
    act(() => crop.close());
    expect(screen.queryByRole("dialog")).toBeNull();
  },
);

it("initializes after the portal image mounts, creates a default square, and cleans up on close", async () => {
  vi.stubGlobal("URL", {
    createObjectURL: () => "blob:test",
    revokeObjectURL: vi.fn(),
  });
  let crop!: ReturnType<typeof useAvatarCrop>;
  function Fixture({ mounted }: { mounted: boolean }) {
    crop = useAvatarCrop({
      initialUrl: "",
      onSuccess: vi.fn(),
      onError: vi.fn(),
    });
    return (
      <div>
        {mounted && crop.open ? <img ref={crop.imageRef} alt="crop" /> : null}
        <output>{String(crop.ready)}</output>
      </div>
    );
  }
  const runtime = {
    api: { uploads: { avatar: vi.fn() } },
  } as unknown as GooseRuntime;
  const view = (mounted: boolean) => (
    <GooseRuntimeProvider runtime={runtime}>
      <Fixture mounted={mounted} />
    </GooseRuntimeProvider>
  );
  const { rerender } = render(view(false));
  act(() =>
    crop.selectFile(new File(["image"], "avatar.png", { type: "image/png" })),
  );
  await act(async () => {
    await crop.upload();
  });
  expect(crop.cropError).toBe("");
  expect(mocks.created).not.toHaveBeenCalled();
  rerender(view(true));
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe("true"),
  );
  expect(mocks.change).toHaveBeenCalledWith(0, 0, 300, 300);
  expect(mocks.transform).toHaveBeenCalledWith(0.75, 0, -0, 0.75, -150, -50);
  act(() => crop.close());
  expect(mocks.destroy).toHaveBeenCalledOnce();
});

it("keeps the 2:1 cover filled on drag, wheel, rotation and reset without encoding previews", async () => {
  vi.stubGlobal("URL", {
    createObjectURL: () => "blob:test",
    revokeObjectURL: vi.fn(),
  });
  let crop!: ReturnType<typeof useAvatarCrop>;
  function Fixture() {
    crop = useAvatarCrop({
      initialUrl: "",
      onSuccess: vi.fn(),
      onError: vi.fn(),
      coverUpload: vi.fn(),
    });
    return (
      <div data-cover="true">
        {crop.open ? <img ref={crop.imageRef} alt="crop" /> : null}
        <output>{String(crop.ready)}</output>
      </div>
    );
  }
  render(
    <GooseRuntimeProvider runtime={{ api: {} } as unknown as GooseRuntime}>
      <Fixture />
    </GooseRuntimeProvider>,
  );
  act(() =>
    crop.selectFile(new File(["image"], "cover.png", { type: "image/png" })),
  );
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe("true"),
  );
  expect(mocks.change).toHaveBeenCalledWith(0, 0, 300, 150);
  act(() => {
    mocks.canvas!.dispatchEvent(
      new CustomEvent("action", {
        detail: { action: "move", startX: 0, startY: 0, endX: 800, endY: 800 },
      }),
    );
  });
  expect(mocks.transform).toHaveBeenLastCalledWith(0.5, 0, -0, 0.5, -150, -100);
  act(() => {
    mocks.canvas!.dispatchEvent(
      new WheelEvent("wheel", { deltaY: -200, clientX: 150, clientY: 75 }),
    );
  });
  expect(crop.zoom).toBeGreaterThan(1);
  act(() => crop.reset());
  act(() => {
    crop.setZoom(2);
    mocks.canvas!.dispatchEvent(
      new CustomEvent("action", {
        detail: { action: "move", startX: 0, startY: 0, endX: 20, endY: 30 },
      }),
    );
  });
  act(() => crop.rotate(1));
  expect(mocks.transform).toHaveBeenLastCalledWith(
    0,
    1.5,
    -1.5,
    0,
    -195,
    -95,
  );
  act(() => crop.reset());
  expect(crop.zoom).toBe(1);
  expect(mocks.transform).toHaveBeenLastCalledWith(0.5, 0, -0, 0.5, -150, -125);
  expect(mocks.toCanvas).not.toHaveBeenCalled();
});
