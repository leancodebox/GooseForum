import type MarkdownIt from "markdown-it";

export function mathMarkdown(source: string, display: boolean) {
  return display ? `$$\n${source}\n$$` : `$${source}$`;
}

function inlineMathClose(source: string, start: number, limit: number) {
  if (source[start] !== "$" || source[start - 1] === "$" || !source[start + 1] || /[ \t\r\n$]/.test(source[start + 1])) return -1;
  for (let end = start + 1; end < limit && source[end] !== "\n"; end++) {
    if (source[end] === "\\" && /[\\$`]/.test(source[end + 1] || "")) { end++; continue; }
    if (source[end] === "`") return -1;
    if (source[end] !== "$") continue;
    const next = source[end + 1] || "";
    if (/[ \t\r\n]/.test(source[end - 1]) || /[\d$]/.test(next)) return -1;
    // A price followed by prose must not consume the opener of a later formula.
    if (/^\d[\d.,]*[ \t]+\p{L}{2}.*\$[A-Za-z\\]$/u.test(source.slice(start + 1, end + 2))) return -1;
    return end;
  }
  return -1;
}

export function isMathMarkdownSource(source: string, display: boolean) {
  if (!source.trim()) return false;
  if (display) return !source.split("\n").some((line) => line.trim() === "$$");
  const markdown = mathMarkdown(source, false);
  return inlineMathClose(markdown, 0, markdown.length) === markdown.length - 1;
}

export function mathExtension(md: MarkdownIt) {
  md.inline.ruler.before("escape", "math_inline", (state, silent) => {
    const { src, pos, posMax } = state;
    const close = inlineMathClose(src, pos, posMax);
    if (close < 0) return false;
    if (!silent) state.push("math_inline", "span", 0).content = src.slice(pos + 1, close);
    state.pos = close + 1;
    return true;
  });

  md.block.ruler.before("fence", "math_block", (state, start, end, silent) => {
    const delimiter = (line: number) => state.sCount[line] >= state.blkIndent && state.sCount[line] - state.blkIndent < 4 &&
      state.src.slice(state.bMarks[line] + state.tShift[line], state.eMarks[line]).trimEnd() === "$$";
    if (!delimiter(start)) return false;
    let close = start + 1;
    while (close < end && !delimiter(close)) {
      if (!state.isEmpty(close) && state.sCount[close] < state.blkIndent) return false;
      close++;
    }
    if (close === end) return false;
    const source = state.getLines(start + 1, close, state.sCount[start], false);
    if (!source.trim()) return false;
    if (silent) return true;
    const token = state.push("math_block", "div", 0);
    token.block = true;
    token.map = [start, close + 1];
    token.content = source;
    state.line = close + 1;
    return true;
  }, { alt: ["paragraph", "reference", "blockquote", "list"] });

  for (const [kind, tag] of [["inline", "span"], ["block", "div"]] as const) {
    md.renderer.rules[`math_${kind}`] = (tokens, index) => {
      const source = md.utils.escapeHtml(tokens[index].content);
      return `<${tag} data-math="${kind}" data-math-source="${source}">${mathMarkdown(source, kind === "block")}</${tag}>`;
    };
  }
}
