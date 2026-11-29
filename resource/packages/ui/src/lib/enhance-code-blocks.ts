const grammars = {
  bash: { label: "Bash", load: () => import("highlight.js/lib/languages/bash") },
  c: { label: "C", load: () => import("highlight.js/lib/languages/c") },
  cpp: { label: "C++", load: () => import("highlight.js/lib/languages/cpp") },
  csharp: { label: "C#", load: () => import("highlight.js/lib/languages/csharp") },
  css: { label: "CSS", load: () => import("highlight.js/lib/languages/css") },
  diff: { label: "Diff", load: () => import("highlight.js/lib/languages/diff") },
  go: { label: "Go", load: () => import("highlight.js/lib/languages/go") },
  graphql: { label: "GraphQL", load: () => import("highlight.js/lib/languages/graphql") },
  ini: { label: "INI", load: () => import("highlight.js/lib/languages/ini") },
  java: { label: "Java", load: () => import("highlight.js/lib/languages/java") },
  javascript: { label: "JavaScript", load: () => import("highlight.js/lib/languages/javascript") },
  json: { label: "JSON", load: () => import("highlight.js/lib/languages/json") },
  kotlin: { label: "Kotlin", load: () => import("highlight.js/lib/languages/kotlin") },
  lua: { label: "Lua", load: () => import("highlight.js/lib/languages/lua") },
  makefile: { label: "Makefile", load: () => import("highlight.js/lib/languages/makefile") },
  markdown: { label: "Markdown", load: () => import("highlight.js/lib/languages/markdown") },
  php: { label: "PHP", load: () => import("highlight.js/lib/languages/php") },
  python: { label: "Python", load: () => import("highlight.js/lib/languages/python") },
  ruby: { label: "Ruby", load: () => import("highlight.js/lib/languages/ruby") },
  rust: { label: "Rust", load: () => import("highlight.js/lib/languages/rust") },
  sql: { label: "SQL", load: () => import("highlight.js/lib/languages/sql") },
  swift: { label: "Swift", load: () => import("highlight.js/lib/languages/swift") },
  typescript: { label: "TypeScript", load: () => import("highlight.js/lib/languages/typescript") },
  xml: { label: "XML", load: () => import("highlight.js/lib/languages/xml") },
  yaml: { label: "YAML", load: () => import("highlight.js/lib/languages/yaml") },
};

type Language = keyof typeof grammars;

const aliases = new Map<string, Language>([
  ["sh", "bash"], ["zsh", "bash"],
  ["h", "c"], ["cc", "cpp"], ["c++", "cpp"], ["hpp", "cpp"],
  ["cs", "csharp"], ["c#", "csharp"], ["patch", "diff"],
  ["golang", "go"], ["gql", "graphql"], ["toml", "ini"],
  ["js", "javascript"], ["jsx", "javascript"], ["mjs", "javascript"], ["cjs", "javascript"],
  ["jsonc", "json"], ["json5", "json"], ["kt", "kotlin"], ["kts", "kotlin"],
  ["make", "makefile"], ["mk", "makefile"], ["md", "markdown"],
  ["py", "python"], ["rb", "ruby"], ["rs", "rust"],
  ["ts", "typescript"], ["tsx", "typescript"], ["mts", "typescript"], ["cts", "typescript"],
  ["html", "xml"], ["svg", "xml"], ["xhtml", "xml"], ["yml", "yaml"],
]);

export const codeLanguages = [
  ...Object.entries(grammars).map(([value, { label }]) => ({ value, label })),
  { value: "html", label: "HTML" },
  { value: "jsx", label: "JSX" },
  { value: "toml", label: "TOML" },
  { value: "tsx", label: "TSX" },
].sort((left, right) => left.label.localeCompare(right.label, "en"));

export function supportedCodeLanguage(label: string) {
  const name = label.toLowerCase();
  return Object.hasOwn(grammars, name) ? name as Language : aliases.get(name);
}

export function loadCodeHighlight(source: string, label: string) {
  const language = supportedCodeLanguage(label);
  if (!language || source.length > 30_000 || !source.trim()) return;
  return Promise.all([import("./highlight-code"), grammars[language].load()]).then(([{ highlightCode }, { default: grammar }]) =>
    highlightCode(source, language, grammar),
  );
}

export function enhanceCodeBlocks(root: HTMLElement) {
  let cancelled = false;
  for (const block of root.querySelectorAll<HTMLElement>("pre > code[class]")) {
    if (block.childElementCount || block.classList.contains("hljs")) continue;
    const label = Array.from(block.classList).find(name => name.startsWith("language-"));
    if (!label) continue;
    void loadCodeHighlight(block.textContent ?? "", label.slice("language-".length))?.then(html => {
      if (cancelled || !root.contains(block)) return;
      block.innerHTML = html;
      block.classList.add("hljs");
    }, () => { /* Keep the original code readable if highlighting fails. */ });
  }

  return () => { cancelled = true; };
}
