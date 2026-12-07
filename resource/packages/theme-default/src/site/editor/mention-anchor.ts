// A textarea exposes character offsets but no DOM Range for its caret. Mirror
// its text layout, including the suffix so wrapped words break in the same place.
export function textareaCaretRect(input: HTMLTextAreaElement): DOMRect {
  const style = getComputedStyle(input);
  const mirror = document.createElement("div");
  Object.assign(mirror.style, {
    position: "fixed", visibility: "hidden", pointerEvents: "none",
    top: "0", left: "0", boxSizing: "border-box", width: input.clientWidth + "px",
    font: style.font, lineHeight: style.lineHeight, letterSpacing: style.letterSpacing,
    wordSpacing: style.wordSpacing, tabSize: style.tabSize, textAlign: style.textAlign,
    direction: style.direction, padding: style.padding, whiteSpace: "pre-wrap",
    overflowWrap: "break-word", wordBreak: style.wordBreak,
  });
  mirror.textContent = input.value.slice(0, input.selectionEnd);
  const suffix = document.createElement("span");
  suffix.textContent = input.value.slice(input.selectionEnd) || "\u200b";
  mirror.append(suffix);
  document.body.append(mirror);
  try {
    const caret = suffix.getClientRects()[0] ?? suffix.getBoundingClientRect();
    const box = input.getBoundingClientRect();
    return new DOMRect(box.left + input.clientLeft + caret.left - input.scrollLeft,
      box.top + input.clientTop + caret.top - input.scrollTop, 0, caret.height);
  } finally {
    mirror.remove();
  }
}
