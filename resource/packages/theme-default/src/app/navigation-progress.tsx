import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

export function NavigationProgress() {
  const { t } = useTranslation("site.contentCommon");
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setVisible(true), 200);
    return () => window.clearTimeout(timer);
  }, []);

  return visible ? (
    <div
      role="progressbar"
      aria-label={t("loading")}
      className="goose-navigation-progress pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 overflow-hidden bg-primary/15"
    >
      <div className="h-full w-1/3 bg-primary motion-reduce:w-full" />
    </div>
  ) : null;
}
