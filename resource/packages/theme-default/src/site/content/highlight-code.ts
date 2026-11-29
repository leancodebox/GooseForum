import type { LanguageFn } from "highlight.js";
import hljs from "highlight.js/lib/core";
import "./highlight-code.css";

export function highlightCode(source: string, language: string, grammar: LanguageFn) {
  if (!hljs.getLanguage(language)) hljs.registerLanguage(language, grammar);
  return hljs.highlight(source, { language, ignoreIllegals: true }).value;
}
