import type { Node } from "prosemirror-model";
import { Plugin } from "prosemirror-state";
import { Decoration, DecorationSet, type EditorView } from "prosemirror-view";

export type CodeToken = { from: number; to: number; className: string };
export type CodeBlockHighlighter = (source: string, language: string) => Promise<readonly CodeToken[]> | undefined;

export function codeBlockHighlighting(highlight: CodeBlockHighlighter) {
  const results = new WeakMap<Node, readonly CodeToken[]>();

  function load(view: EditorView) {
    view.state.doc.descendants((node) => {
      if (node.type.name !== "code_block") return;
      if (results.has(node)) return false;
      results.set(node, []);
      const language = String(node.attrs.params).trim().split(/\s+/, 1)[0];
      void highlight(node.textContent, language)?.then(tokens => {
        results.set(node, tokens);
        if (tokens.length && !view.isDestroyed && view.state.plugins.includes(plugin)) {
          view.dispatch(view.state.tr.setMeta("addToHistory", false));
        }
      }, () => { /* The source remains editable when highlighting fails. */ });
      return false;
    });
  }

  const plugin = new Plugin({
    props: {
      decorations(state) {
        const decorations: Decoration[] = [];
        state.doc.descendants((node, pos) => {
          if (node.type.name !== "code_block") return;
          for (const { from, to, className } of results.get(node) ?? []) {
            decorations.push(Decoration.inline(pos + 1 + from, pos + 1 + to, { class: className }));
          }
          return false;
        });
        return DecorationSet.create(state.doc, decorations);
      },
    },
    view(editor) {
      let timer: ReturnType<typeof setTimeout> | undefined;
      load(editor);
      return {
        update(view, previous) {
          if (view.state.doc === previous.doc) return;
          clearTimeout(timer);
          timer = setTimeout(() => load(view), 80);
        },
        destroy() { clearTimeout(timer); },
      };
    },
  });
  return plugin;
}
