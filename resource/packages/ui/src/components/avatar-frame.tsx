declare const __FRAME_VERSIONS__: Record<string, string>;
const frameVersions = typeof __FRAME_VERSIONS__ === "undefined" ? {} : __FRAME_VERSIONS__;

// Center and diameter of the circular opening in each 1280-unit illustration.
const geometry: Record<string, [number, number, number]> = {
  goose: [620, 700, 932],
  crown: [621, 695, 876],
};

export function AvatarFrameImage({ url, animate = false }: { url?: string; animate?: boolean }) {
  if (!url) return null;
  const code = /^\/static\/frames\/(\w+)\.(?:webp|svg)$/.exec(url)?.[1];
  const motion = url.startsWith("/static/frames/motion/");
  // Motion artwork has a centered 100-unit opening. The goose needs extra headroom.
  const size = motion ? (url.endsWith("/peek.svg") ? 160 : 128) : 1280;
  const [x, y, d] = (code && geometry[code]) || [size / 2, size / 2, motion ? 100 : 1024];
  const version = frameVersions[url];
  const src = version ? url + "?v=" + version : url;
  const image = (
    <img
      key={src}
      src={src}
      alt=""
      draggable={false}
      referrerPolicy="no-referrer"
      onError={(e) => {
        e.currentTarget.hidden = true;
      }}
      className="pointer-events-none absolute z-[1] max-w-none select-none"
      style={{
        width: (size * 100) / d + "%",
        height: (size * 100) / d + "%",
        left: 50 - (x * 100) / d + "%",
        top: 50 - (y * 100) / d + "%",
      }}
    />
  );
  // The server keeps uploaded SVGs still by default. Built-ins animate via :target.
  if (!animate || !(motion || url.startsWith("/api/avatar-frames/svg/"))) return image;
  return (
    <picture className="contents">
      <source media="(prefers-reduced-motion: no-preference)" srcSet={src + (version ? "&" : "?") + "motion#play"} />
      {image}
    </picture>
  );
}
