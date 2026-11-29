import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { isMathMarkdownSource } from "@gooseforum/markdown";
import { Button } from "@gooseforum/ui/components/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@gooseforum/ui/components/dialog";
import { Input } from "@gooseforum/ui/components/input";
import { Textarea } from "@gooseforum/ui/components/textarea";
import { renderMath } from "@gooseforum/ui/lib/render-math";

export function MathDialog({ display, initialSource, documentChanged, onApply, onDelete, onClose, onRestoreFocus }: {
  display: boolean;
  initialSource?: string;
  documentChanged: boolean;
  onApply(source: string): void;
  onDelete?(): void;
  onClose(): void;
  onRestoreFocus(): void;
}) {
  const { t } = useTranslation("site.publish");
  const [source, setSource] = useState(initialSource ?? (display ? "\\frac{a}{b}" : "x^2"));
  const [preview, setPreview] = useState<{ source: string; html?: string }>();
  const normalized = source.trim();
  const validSource = isMathMarkdownSource(normalized, display);
  const current = preview?.source === normalized ? preview : undefined;
  const pending = validSource && !current;

  useEffect(() => {
    if (!validSource) return;
    let active = true;
    const timer = setTimeout(() => {
      void renderMath(normalized, display).then((html) => {
        if (active) setPreview({ source: normalized, html });
      }, () => {
        if (active) setPreview({ source: normalized });
      });
    }, 150);
    return () => { active = false; clearTimeout(timer); };
  }, [display, normalized, validSource]);

  const Source = display ? Textarea : Input;
  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent showCloseButton={false} aria-describedby={undefined}
        onCloseAutoFocus={(event) => { event.preventDefault(); onRestoreFocus(); }}>
        <DialogHeader><DialogTitle>{t(display ? "math.block" : "math.inline")}</DialogTitle></DialogHeader>
        <Source aria-label={t("math.source")} value={source} onChange={(event) => setSource(event.target.value)}
          spellCheck={false} autoCapitalize="off" className="font-mono" />
        <div data-slot="math-dialog-preview" aria-busy={pending} className="overflow-auto rounded-lg border p-3 text-center">
          {current?.html && validSource ? <div dangerouslySetInnerHTML={{ __html: current.html }} />
            : normalized && (!validSource || current) ? <p role="alert" className="text-destructive">{t("math.invalid")}</p>
              : <p className="text-muted-foreground">{t("preview")}</p>}
        </div>
        {documentChanged && <p role="alert" className="text-destructive">{t("math.documentChanged")}</p>}
        <DialogFooter className="flex-row flex-wrap justify-end">
          {onDelete && <Button type="button" variant="destructive" className="me-auto" disabled={documentChanged} onClick={onDelete}>{t("math.delete")}</Button>}
          <Button type="button" variant="outline" onClick={onClose}>{t("cancel")}</Button>
          <Button type="button" disabled={documentChanged || !validSource || !current?.html} onClick={() => onApply(normalized)}>{t("math.apply")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
