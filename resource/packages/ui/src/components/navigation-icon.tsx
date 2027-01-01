import { createContext, Suspense, use, type ReactNode } from "react";
import { Icon, type LucideIconData } from "lucide-react";

type NavigationIconProps = { name?: string; fallback?: ReactNode; loadMissingFromCatalog?: boolean };

export const PageNavigationIcons = createContext<Record<string, LucideIconData> | undefined>(undefined);

type IconCatalog = Awaited<ReturnType<typeof import("./navigation-icon-dynamic").fetchCatalog>>;
let readyCatalog: IconCatalog | null | undefined;
let catalogRequest: Promise<IconCatalog | null> | undefined;

export function loadNavigationIconCatalog() {
  if (readyCatalog) return Promise.resolve(readyCatalog);
  return catalogRequest ??= import("./navigation-icon-dynamic")
    .then(module => module.fetchCatalog())
    .catch(() => null)
    .then(icons => {
      readyCatalog = icons;
      catalogRequest = undefined;
      return icons;
    });
}

export function preloadNavigationIcons(names: Iterable<string | undefined>) {
  for (const name of names) {
    if (name) return loadNavigationIconCatalog();
  }
}

export function NavigationIconContent({ name, fallback, loadMissingFromCatalog }: NavigationIconProps) {
  const icons = use(PageNavigationIcons);
  if (!name) return fallback ?? null;
  let icon = icons && Object.hasOwn(icons, name) ? icons[name] : undefined;
  if (!icons || (!icon && loadMissingFromCatalog)) {
    const catalog = readyCatalog === undefined ? use(loadNavigationIconCatalog()) : readyCatalog;
    icon = catalog?.get(name);
  }
  return icon ? <Icon icon={icon} aria-hidden="true" className="size-4 shrink-0" /> : fallback ?? null;
}

export function NavigationIcon(props: NavigationIconProps) {
  return (
    <Suspense fallback={<span aria-hidden="true" className="size-4 shrink-0" />}>
      <NavigationIconContent {...props} />
    </Suspense>
  );
}
