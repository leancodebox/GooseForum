import { useEffect, useImperativeHandle, useRef, type ComponentProps } from "react";
import { enhanceMarkdownContent, markdownPresentationClasses } from "../lib/markdown-presentation";
import { enhanceMermaid, type MermaidLabels } from "../lib/render-mermaid";
import { cn } from "../lib/utils";

export type { MermaidLabels } from "../lib/render-mermaid";

export function MarkdownContent({
  html,
  variant = "post",
  mermaidLabels,
  className,
  ref,
  ...props
}: Omit<ComponentProps<"div">, "children" | "dangerouslySetInnerHTML"> & {
  html: string;
  variant?: "post" | "announcement";
  mermaidLabels?: MermaidLabels;
}) {
  const element = useRef<HTMLDivElement>(null);
  useImperativeHandle(ref, () => element.current!, []);
  const diagram = mermaidLabels?.diagram;
  const code = mermaidLabels?.code;

  useEffect(() => {
    if (element.current) return enhanceMarkdownContent(element.current);
  }, [html]);

  useEffect(() => {
    if (element.current) return enhanceMermaid(element.current, diagram && code ? { diagram, code } : undefined);
  }, [html, diagram, code]);

  return (
    <div
      {...props}
      ref={element}
      className={cn(markdownPresentationClasses[variant], className)}
      data-content-variant={variant}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
