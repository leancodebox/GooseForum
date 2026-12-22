import { closeHistory } from "prosemirror-history";
import { TextSelection, type EditorState } from "prosemirror-state";
import { Decoration, DecorationSet, type EditorView } from "prosemirror-view";

function previewWidget(anchor: HTMLAnchorElement, url: string, dismiss: string, icon: SVGElement) {
  return (view: EditorView, getPos: () => number | undefined) => {
    const wrap = document.createElement("span");
    wrap.dataset.slot = "onebox-preview";
    wrap.dataset.onebox = "1";
    wrap.className = anchor.classList.contains("onebox") ? "onebox-card-widget" : "onebox-title-widget";
    const link = anchor.cloneNode(true) as HTMLAnchorElement;
    link.title = url;
    wrap.appendChild(link);
    wrap.onmousedown = event => event.preventDefault();
    link.onclick = event => {
      if (event.ctrlKey || event.metaKey) return;
      event.preventDefault();
      const from = getPos();
      if (from === undefined) return;
      view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, from, from + url.length)));
      view.focus();
    };
    const button = document.createElement("button");
    button.type = "button";
    button.title = dismiss;
    button.setAttribute("aria-label", dismiss);
    button.appendChild(icon.cloneNode(true));
    button.onclick = () => {
      const from = getPos();
      if (!view.editable || from === undefined) return;
      const to = from + url.length;
      const { state } = view;
      if (state.doc.textBetween(from, to) !== url) return;
      // The Markdown serializer writes a link whose label equals its URL as <url>.
      const tr = closeHistory(state.tr).addMark(from, to, state.schema.marks.link.create({ href: url }));
      view.dispatch(tr.setSelection(TextSelection.create(tr.doc, to)));
      view.focus();
    };
    wrap.appendChild(button);
    return wrap;
  };
}

// Keep the original editable text and undo history. Recheck its boundaries on
// every edit so a late response cannot replace a longer URL or a marked link.
export function oneboxDecorations(html: string, dismiss: string, icon: SVGElement) {
  const template = document.createElement("template");
  template.innerHTML = html;
  const previews = new Map<string, HTMLAnchorElement>();
  for (const anchor of template.content.querySelectorAll<HTMLAnchorElement>("p[data-onebox-source] > a")) {
    const url = anchor.parentElement?.dataset.oneboxSource;
    if (url) previews.set(url, anchor);
  }
  return ({ doc, selection }: EditorState) => {
    if (!previews.size) return DecorationSet.empty;
    const decorations: Decoration[] = [];
    const pending = new Map(previews);
    doc.forEach((block, pos) => {
      if (!pending.size || block.type.name !== "paragraph") return;
      const text = block.textBetween(0, block.content.size, "", node => node.type.name === "hard_break" ? "\n" : "\ufffc");
      block.forEach((node, offset) => {
        if (!node.text || node.marks.length || !pending.size) return;
        for (const match of node.text.matchAll(/https?:\/\/[^\s<>]+/g)) {
          const start = offset + match.index;
          if (start && !/[\s(*_~]/.test(text[start - 1])) continue;
          const entry = Array.from(pending).find(([url]) =>
            match[0].startsWith(url) && /^[.,;:!?)\]]*$/.test(match[0].slice(url.length)));
          if (!entry) continue;
          const [url, anchor] = entry;
          const end = text.indexOf("\n", start);
          const line = text.slice(text.lastIndexOf("\n", start) + 1, end < 0 ? undefined : end);
          if (anchor.classList.contains("onebox") !== (line.trim() === url)) continue;
          pending.delete(url);
          const from = pos + 1 + start;
          const to = from + url.length;
          if (selection.from < to && selection.to > from) continue;
          decorations.push(
            Decoration.inline(from, to, { class: "onebox-source" }),
            Decoration.widget(from, previewWidget(anchor, url, dismiss, icon), {
              key: url + anchor.className + anchor.textContent + dismiss,
              stopEvent: () => true, ignoreSelection: true, marks: [],
            }),
          );
        }
      });
    });
    return DecorationSet.create(doc, decorations);
  };
}
