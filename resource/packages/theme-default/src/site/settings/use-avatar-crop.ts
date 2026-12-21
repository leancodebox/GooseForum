import { canvasWebpFile as canvasFile } from "@gooseforum/ui/lib/canvas-webp";
import {
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type RefObject,
  type SetStateAction,
} from "react";
import { useGooseRuntime } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";

import { bindCropper, cropTemplate } from "./profile-crop";

export type AvatarCropController = {
  avatarUrl: string;
  setAvatarUrl: Dispatch<SetStateAction<string>>;
  inputRef: RefObject<HTMLInputElement | null>;
  imageRef: (element: HTMLImageElement | null) => void;
  sourceUrl: string;
  previewRef: RefObject<HTMLDivElement | null>;
  zoom: number;
  setZoom(value: number): void;
  rotate(direction: 1 | -1): void;
  reset(): void;
  open: boolean;
  uploading: boolean;
  ready: boolean;
  cropError: string;
  choose(): void;
  selectFile(file?: File): void;
  close(): void;
  upload(): Promise<void>;
};

export function useAvatarCrop({
  initialUrl,
  onSuccess,
  onError,
  coverUpload,
}: {
  initialUrl: string;
  onSuccess(url: string): void;
  onError(message: string): void;
  coverUpload?(file: File): Promise<string>;
}) {
  const runtime = useGooseRuntime();
  const isCover = Boolean(coverUpload);
  const previewRef = useRef<HTMLDivElement>(null);
  const [zoom, setZoom] = useState(1);
  const editor = useRef<ReturnType<typeof bindCropper> | null>(null);
  const serverError = useServerErrorMessage();
  const inputRef = useRef<HTMLInputElement>(null);
  const [imageElement, imageRef] = useState<HTMLImageElement | null>(null);
  const cropperRef = useRef<import("cropperjs").default | undefined>(undefined);
  const sourceFile = useRef<File | undefined>(undefined);
  const [avatarUrl, setAvatarUrl] = useState(initialUrl);
  const [sourceUrl, setSourceUrl] = useState("");
  const [open, setOpen] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [cropError, setCropError] = useState("");
  const [ready, setReady] = useState(false);

  useEffect(() => {
    if (!open || !sourceUrl || !imageElement) return;
    let active = true;
    let instance: import("cropperjs").default | undefined;
    void import("cropperjs")
      .then(async ({ default: Cropper }) => {
        if (!active || !imageElement.isConnected) return;
        instance = new Cropper(imageElement, { template: cropTemplate });
        await instance.getCropperImage()!.$ready();
        if (!active) return;
        const previews = Array.from(
          previewRef.current?.querySelectorAll<HTMLElement>(
            "[data-crop-preview]",
          ) ?? [],
        );
        editor.current = bindCropper(instance, previews, setZoom);
        cropperRef.current = instance;
        setReady(true);
      })
      .catch(() => {
        if (active) setCropError("裁剪组件加载失败，请刷新页面后重试。");
      });
    return () => {
      active = false;
      editor.current?.destroy();
      editor.current = null;
      instance?.destroy();
      cropperRef.current = undefined;
    };
  }, [open, sourceUrl, imageElement]);

  useEffect(
    () => () => {
      if (sourceUrl) URL.revokeObjectURL(sourceUrl);
    },
    [sourceUrl],
  );

  function choose() {
    inputRef.current?.click();
  }

  function selectFile(file?: File) {
    if (!file) return;
    if (!file.type.startsWith("image/")) return onError("请选择图片文件。");
    if (file.size > 5 * 1024 * 1024) return onError("图片不能超过 5 MB。");
    sourceFile.current = file;
    setSourceUrl(URL.createObjectURL(file));
    setZoom(1);
    setCropError("");
    setReady(false);
    setOpen(true);
    if (inputRef.current) inputRef.current.value = "";
  }

  function close() {
    if (uploading) return;
    setOpen(false);
    sourceFile.current = undefined;
    setCropError("");
    setSourceUrl("");
  }

  async function upload() {
    const selection = cropperRef.current?.getCropperSelection();
    const file = sourceFile.current;
    if (!ready || uploading || !selection || !file) return;
    setUploading(true);
    setCropError("");
    try {
      const large = await selection.$toCanvas({
        width: isCover ? 1200 : 300,
        height: isCover ? 600 : 300,
        beforeDraw(context) {
          context.imageSmoothingEnabled = true;
          context.imageSmoothingQuality = "high";
        },
      });
      const result = coverUpload
        ? await coverUpload(await canvasFile(large, file.name, 0.86))
        : await runtime.api.uploads.avatar([
            await canvasFile(large, file.name, 0.86),
            await canvasFile(
              resizeCanvas(large, 96),
              "avatar_medium.webp",
              0.9,
            ),
          ]);
      setAvatarUrl(result);
      onSuccess(result);
      setOpen(false);
      setSourceUrl("");
      sourceFile.current = undefined;
      setReady(false);
    } catch (reason) {
      const message = serverError(
        reason,
        isCover ? "背景上传失败。" : "头像上传失败。",
      );
      setCropError(message);
      onError(message);
    } finally {
      setUploading(false);
    }
  }

  const controller: AvatarCropController = {
    avatarUrl,
    setAvatarUrl,
    inputRef,
    imageRef,
    sourceUrl,
    previewRef,
    zoom,
    setZoom: (value) => editor.current?.setZoom(value),
    rotate: (direction) => editor.current?.rotate(direction),
    reset: () => editor.current?.reset(),
    open,
    uploading,
    ready,
    cropError,
    choose,
    selectFile,
    close,
    upload,
  };
  return controller;
}

function resizeCanvas(source: HTMLCanvasElement, size: number) {
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const context = canvas.getContext("2d");
  if (!context) throw new Error("无法处理头像。");
  context.imageSmoothingEnabled = true;
  context.imageSmoothingQuality = "high";
  context.drawImage(source, 0, 0, size, size);
  return canvas;
}
