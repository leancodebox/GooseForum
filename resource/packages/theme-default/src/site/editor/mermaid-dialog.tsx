import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@gooseforum/ui/components/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@gooseforum/ui/components/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@gooseforum/ui/components/tabs";
import { Textarea } from "@gooseforum/ui/components/textarea";
import { watchMermaidTheme } from "@gooseforum/ui/lib/mermaid-theme";
import { renderMermaid } from "@gooseforum/ui/lib/render-mermaid";

const templates = {
  flowchart: "flowchart TD\n  A --> B",
  sequence: "sequenceDiagram\n  A->>B: Request\n  B-->>A: Response",
  state: "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Working\n  Working --> [*]",
  gantt: "gantt\n  dateFormat YYYY-MM-DD\n  todayMarker off\n  Planning :a, 2026-01-01, 3d\n  Delivery :after a, 5d",
  blank: "",
};

type Preview = { source: string; status: "ready"; svg: string } | { source: string; status: "error"; message: string };

export function MermaidDialog({ initialSource, documentChanged, onApply, onDelete, onClose, onRestoreFocus }: {
  initialSource?: string;
  documentChanged: boolean;
  onApply(source: string): void;
  onDelete?(): void;
  onClose(): void;
  onRestoreFocus(): void;
}) {
  const { t } = useTranslation("site.publish");
  const sourceId = useId();
  const [source, setSource] = useState(initialSource ?? templates.flowchart);
  const [pane, setPane] = useState("source");
  const [result, setResult] = useState<Preview>();
  const current = result?.source === source ? result : undefined;
  const empty = !source.trim();
  const pending = !empty && !current;
  const visible = !empty && result?.status === "ready" ? result : undefined;

  useEffect(() => {
    if (!source.trim()) return;
    let revision = 0;
    let timer: ReturnType<typeof setTimeout>;
    const render = () => {
      const current = ++revision;
      clearTimeout(timer);
      timer = setTimeout(() => {
        void renderMermaid(source).then(
          ({ svg }) => { if (current === revision) setResult({ source, status: "ready", svg }); },
          (error: unknown) => {
            if (current !== revision) return;
            const message = error && typeof error === "object" && "message" in error ? String(error.message) : String(error);
            setResult({ source, status: "error", message });
          },
        );
      }, 260);
    };
    render();
    const stopWatching = watchMermaidTheme(render);
    return () => { revision++; clearTimeout(timer); stopWatching(); };
  }, [source]);

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent
        showCloseButton={false}
        aria-describedby={undefined}
        className="max-h-[calc(100dvh-2rem)] min-w-0 overflow-y-auto sm:max-w-4xl"
        onCloseAutoFocus={(event) => { event.preventDefault(); onRestoreFocus(); }}
      >
        <DialogHeader className="flex-row flex-wrap items-center justify-between gap-3 text-left">
          <DialogTitle>{t("mermaid.title")}</DialogTitle>
          <Select value="" onValueChange={(template) => {
            if (!Object.hasOwn(templates, template)) return;
            setSource(templates[template as keyof typeof templates]);
            setPane("source");
          }}>
            <SelectTrigger size="sm" aria-label={t("mermaid.template")}><SelectValue placeholder={t("mermaid.template")} /></SelectTrigger>
            <SelectContent>
              {(Object.keys(templates) as Array<keyof typeof templates>).map((template) => (
                <SelectItem key={template} value={template}>{t(`mermaid.templates.${template}`)}</SelectItem>
              ))}
            </SelectContent>
          </Select>
        </DialogHeader>
        <Tabs value={pane} onValueChange={setPane}>
          <TabsList className="md:hidden">
            <TabsTrigger value="source">{t("mermaid.source")}</TabsTrigger>
            <TabsTrigger value="preview">{t("preview")}</TabsTrigger>
          </TabsList>
          <div className="grid min-w-0 gap-3 md:grid-cols-2">
            <TabsContent forceMount value="source" className="min-w-0 data-[state=inactive]:hidden md:data-[state=inactive]:block">
              <label htmlFor={sourceId} className="mb-2 hidden text-sm font-medium md:block">{t("mermaid.source")}</label>
              <Textarea id={sourceId} aria-label={t("mermaid.source")} value={source} onChange={(event) => setSource(event.target.value)}
                spellCheck={false} autoCapitalize="off" wrap="off" className="h-[min(46dvh,26rem)] resize-none overflow-auto font-mono" />
              {current?.status === "error" && <p role="status" className="mt-2 text-destructive md:hidden">{t("mermaid.error")}</p>}
            </TabsContent>
            <TabsContent forceMount value="preview" className="min-w-0 data-[state=inactive]:hidden md:data-[state=inactive]:block">
              <h3 className="mb-2 hidden text-sm font-medium md:block">{t("preview")}</h3>
              <div aria-busy={pending} className="h-[min(46dvh,26rem)] overflow-auto" data-slot="mermaid-dialog-preview">
                {current?.status === "error" ? (
                  <div role="alert" className="gf-content-diagram-mermaid text-destructive">
                    <p className="font-medium">{t("mermaid.error")}</p>
                    <pre className="mt-2 whitespace-pre-wrap break-words font-mono text-xs">{current.message}</pre>
                  </div>
                ) : visible ? (
                  <div className="gf-content-diagram gf-content-diagram-mermaid" dangerouslySetInnerHTML={{ __html: visible.svg }} />
                ) : (
                  <p className="gf-content-diagram-mermaid text-muted-foreground">{t(empty ? "mermaid.empty" : "mermaid.rendering")}</p>
                )}
              </div>
            </TabsContent>
          </div>
        </Tabs>
        {documentChanged && <p role="alert" className="text-destructive">{t("mermaid.documentChanged")}</p>}
        <DialogFooter className="flex-row flex-wrap justify-end">
          {onDelete && <Button type="button" variant="destructive" className="me-auto" disabled={documentChanged} onClick={onDelete}>{t("mermaid.delete")}</Button>}
          <Button type="button" variant="outline" onClick={onClose}>{t("cancel")}</Button>
          <Button type="button" disabled={documentChanged || current?.status !== "ready"} onClick={() => onApply(source)}>{t("mermaid.apply")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
