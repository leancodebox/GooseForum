// Center and diameter of the circular opening in each 1280-unit illustration.
const geometry: Record<string, [number, number, number]> = {
  goose: [608, 686, 932],
  sprout: [615, 682, 934],
  galaxy: [619, 635, 927],
  crown: [621, 695, 876],
  laurel: [616, 610, 970],
  aurora: [618, 631, 926],
  winter: [620, 618, 908],
  festival: [607, 627, 920],
};

export function AvatarFrameImage({ url }: { url?: string }) {
  if (!url) return null;
  const code = /^\/static\/frames\/(\w+)\.webp$/.exec(url)?.[1];
  const [x, y, d] = (code && geometry[code]) || [640, 640, 1024];
  return (
    <img
      key={url}
      src={url}
      alt=""
      draggable={false}
      referrerPolicy="no-referrer"
      onError={(e) => {
        e.currentTarget.hidden = true;
      }}
      className="pointer-events-none absolute z-[1] max-w-none select-none"
      style={{
        width: 128000 / d + "%",
        height: 128000 / d + "%",
        left: 50 - (x * 100) / d + "%",
        top: 50 - (y * 100) / d + "%",
      }}
    />
  );
}
