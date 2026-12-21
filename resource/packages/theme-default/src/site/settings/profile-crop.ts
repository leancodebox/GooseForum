import type Cropper from "cropperjs";

export const maxZoom = 4;
let nextSelectionId = 0;

export const cropTemplate = `
  <cropper-canvas background>
    <cropper-image translatable scalable initial-fit="cover"></cropper-image>
    <cropper-selection initial-coverage="1"></cropper-selection>
    <cropper-handle action="move" plain></cropper-handle>
  </cropper-canvas>`;

export function bindCropper(
  cropper: Cropper,
  previews: HTMLElement[],
  onZoom: (zoom: number) => void,
) {
  const image = cropper.getCropperImage()!;
  const canvas = cropper.getCropperCanvas()!;
  const selection = cropper.getCropperSelection()!;
  const { naturalWidth, naturalHeight } = image.$image;
  const events = new AbortController();
  let width = 0,
    height = 0;
  let zoom = 1,
    turns = 0,
    x = 0,
    y = 0;

  function coverScale() {
    return turns % 2
      ? Math.max(width / naturalHeight, height / naturalWidth)
      : Math.max(width / naturalWidth, height / naturalHeight);
  }

  function paint() {
    const w = turns % 2 ? naturalHeight : naturalWidth;
    const h = turns % 2 ? naturalWidth : naturalHeight;
    const scale = coverScale() * zoom;
    const dx = Math.max(0, (w * scale - width) / 2);
    const dy = Math.max(0, (h * scale - height) / 2);
    x = Math.max(-dx, Math.min(dx, x));
    y = Math.max(-dy, Math.min(dy, y));
    const a = [1, 0, -1, 0][turns] * scale;
    const b = [0, 1, 0, -1][turns] * scale;
    image.$setTransform(
      a,
      b,
      -b,
      a,
      x + (width - naturalWidth) / 2,
      y + (height - naturalHeight) / 2,
    );
  }

  function resize() {
    const rect = canvas.getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    if (width && height) {
      x *= rect.width / width;
      y *= rect.height / height;
    }
    width = rect.width;
    height = rect.height;
    selection.$change(0, 0, width, height);
    paint();
  }

  function setZoom(value: number, cx = 0, cy = 0) {
    const next = Math.min(maxZoom, Math.max(1, value));
    if (next === zoom) return;
    x = cx + ((x - cx) * next) / zoom;
    y = cy + ((y - cy) * next) / zoom;
    zoom = next;
    paint();
    onZoom(zoom);
  }

  // Cropper normalizes pointer/touch actions; keep zoom anchored at the gesture.
  const capture = { capture: true, signal: events.signal };
  canvas.addEventListener(
    "action",
    (event) => {
      event.preventDefault();
      const d = (event as CustomEvent).detail;
      if (d.action === "move") {
        x += d.endX - d.startX;
        y += d.endY - d.startY;
        paint();
      } else if (d.scale) {
        const rect = canvas.getBoundingClientRect();
        setZoom(
          zoom * (1 + d.scale),
          d.centerX - window.scrollX - rect.left - width / 2,
          d.centerY - window.scrollY - rect.top - height / 2,
        );
      }
    },
    capture,
  );
  // Preserve fine trackpad deltas instead of Cropper's fixed wheel steps.
  (cropper.container as HTMLElement).addEventListener(
    "wheel",
    (event) => {
      event.preventDefault();
      event.stopImmediatePropagation();
      const rect = canvas.getBoundingClientRect();
      const delta = event.deltaY * (event.deltaMode === 0 ? 1 : 16);
      setZoom(
        zoom * Math.exp(-delta * 0.002),
        event.clientX - rect.left - width / 2,
        event.clientY - rect.top - height / 2,
      );
    },
    { ...capture, passive: false },
  );

  selection.precise = true;
  selection.id = "profile-crop-" + ++nextSelectionId;
  resize();
  const viewers = previews.map((host) => {
    const viewer = document.createElement("cropper-viewer");
    viewer.setAttribute("selection", "#" + selection.id);
    viewer.setAttribute("resize", "vertical");
    viewer.style.width = "100%";
    host.append(viewer);
    return viewer;
  });
  const observer = new ResizeObserver(resize);
  observer.observe(canvas);

  return {
    setZoom,
    rotate(direction: 1 | -1) {
      // Keep the same source point centered when a quarter turn changes the fit.
      const previous = coverScale();
      turns = (turns + direction + 4) % 4;
      const factor = previous ? (direction * coverScale()) / previous : direction;
      [x, y] = [-factor * y, factor * x];
      paint();
    },
    reset() {
      zoom = 1;
      turns = x = y = 0;
      paint();
      onZoom(zoom);
    },
    destroy() {
      events.abort();
      observer.disconnect();
      viewers.forEach((v) => v.remove());
    },
  };
}
