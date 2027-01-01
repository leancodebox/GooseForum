import type { LucideIconData, LucideIconNode } from "lucide-react";

type PickerIcon = Pick<LucideIconData, "size" | "aliases"> & { node: (string | LucideIconNode)[] };

export async function fetchCatalog() {
  const response = await fetch(new URL("../../../../icons/generated/lucide.json", import.meta.url));
  if (!response.ok) throw new Error("Could not load the navigation icon catalog");
  const { icons, aliases = {} } = await response.json() as {
    icons: Record<string, PickerIcon>;
    aliases?: Record<string, string>;
  };
  // Searching only needs names. Expand path strings once per displayed glyph.
  const cache = new Map<string, LucideIconData>();
  return {
    names: [...Object.keys(icons), ...Object.keys(aliases)],
    get(name: string) {
      const id = Object.hasOwn(aliases, name) ? aliases[name] : name;
      if (!Object.hasOwn(icons, id)) return;
      let icon = cache.get(id);
      if (!icon) {
        const { node, ...metadata } = icons[id];
        icon = {
          ...metadata,
          name: id,
          node: node.map((part, key) => typeof part === "string" ? ["path", { d: part, key }] : part),
        };
        cache.set(id, icon);
      }
      return icon;
    },
  };
}
