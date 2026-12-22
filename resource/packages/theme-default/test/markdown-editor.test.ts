import { describe, expect, it } from "vitest";
import { analyzeVisualMarkdown, insertBlock, insertInline, markdownFence, renderMarkdown, selectedMarkdownFence, visualMarkdownRestriction } from "@gooseforum/markdown";
import { parseEditableVisualMarkdown, serializeVisualMarkdown } from "../src/site/editor/visual-markdown-schema";

describe("React Markdown editor primitives", () => {
  it("keys previews by eligible links and their layout, not the surrounding draft", () => {
    const url = "https://www.bilibili.com/video/BV1qCCnz2Enx/?spm_id_from=333.337.search-card.all.click";
    const key = (value: string) => analyzeVisualMarkdown(value).oneboxKey;
    expect(key(url)).toBe("card:" + url);
    expect(key("before\n" + url + "\n\nmore")).toBe(key(url));
    expect(key("see " + url)).toBe("inline:" + url);
    expect(key("see " + url + " now")).toBe(key("see " + url));
    expect(key(url + "\nhttps://go.dev/doc")).not.toBe(key("https://go.dev/doc\n" + url));
    for (const source of ["<" + url + ">", "> " + url, "- " + url, "[video](" + url + ")", "`" + url + "`"]) {
      expect(key(source)).toBe("");
    }
  });

  it.each([
    ["- [ ] Next\n- [x] Done\n- Ordinary", "- [ ] Next\n- [x] Done\n- Ordinary", [false, true, null]],
    ["> 1. [X] **Done**", "> 1. [x] **Done**", [true]],
    ["- Parent\n  - [x] Nested", "- Parent\n  - [x] Nested", [null, true]],
    ["- [x]\tDone\n- [ ]", "- [x] Done\n- [ ]", [true, false]],
  ] as const)("round-trips task items for %s", (source, expected, checks) => {
    expect(visualMarkdownRestriction(source)).toBeNull();
    const doc = parseEditableVisualMarkdown(source);
    const checked: unknown[] = [];
    doc.descendants(node => {
      if (node.type.name === "list_item") checked.push(node.attrs.checked);
    });
    expect(checked).toEqual(checks);
    expect(serializeVisualMarkdown(doc)).toBe(expected);
    for (const input of [source, expected]) {
      const html = renderMarkdown(input);
      expect(html.match(/type="checkbox"/g)).toHaveLength(checks.filter(check => check !== null).length);
      expect(html.match(/checked=""/g) ?? []).toHaveLength(checks.filter(check => check === true).length);
    }
  });

  it.each(["```markdown\n- [x] Example\n```", "    - [ ] Example", "`- [x] Example`", "- ```markdown\n  - [x] Example\n  ```"])(
    "keeps task markers inside code for %s",
    source => {
      expect(visualMarkdownRestriction(source)).toBeNull();
      const checked: unknown[] = [];
      parseEditableVisualMarkdown(source).descendants(node => {
        if (node.type.name === "list_item") checked.push(node.attrs.checked);
      });
      expect(checked.filter(check => check !== null)).toEqual([]);
    },
  );

  it("round-trips inline and display formulas while keeping currency and literal dollars as text", () => {
    const source = "# Formula $x_1^2$\n\nPrices $20 and $30. Literal \\$x\\$ and `$code$`.\n\n> $$\n> \\frac{a}{b}\n> $$";
    const doc = parseEditableVisualMarkdown(source);
    const formulaTypes: string[] = [];
    doc.descendants((node) => { if (node.type.name.startsWith("math_")) formulaTypes.push(node.type.name); });
    expect(formulaTypes).toEqual(["math_inline", "math_block"]);
    const result = serializeVisualMarkdown(doc);
    expect(result).toContain("# Formula $x_1^2$");
    expect(result).toContain("> $$\n> \\frac{a}{b}\n> $$");
    expect(renderMarkdown(result)).toContain("Prices $20 and $30. Literal $x$ and <code>$code$</code>.");
    expect(renderMarkdown("Before\n$$\ny^2\n$$\nAfter")).toContain('data-math="block" data-math-source="y^2"');
    expect(renderMarkdown("Price $20 per book ($x^2$) and $2 + 3$.")).toContain(
      'Price $20 per book (<span data-math="inline" data-math-source="x^2">$x^2$</span>) and <span data-math="inline" data-math-source="2 + 3">',
    );
  });

  it("round-trips visual Markdown marks, lists, code, and tables", () => {
    const source = [
      "# Heading",
      "",
      "A **bold** and ~~removed~~ line.",
      "",
      "- one",
      "- two",
      "",
      "```ts",
      "const value = 1",
      "```",
      "",
      "| Name | Value |",
      "| --- | --- |",
      "| Goose | Forum |",
    ].join("\n");
    const serialized = serializeVisualMarkdown(parseEditableVisualMarkdown(source));
    expect(serialized).toContain("# Heading");
    expect(serialized).toContain("**bold**");
    expect(serialized).toContain("~~removed~~");
    expect(serialized).toContain("const value = 1");
    expect(serialized).toContain("| Name | Value |");
  });

  it("preserves selection positions for inline and block edits", () => {
    expect(insertInline("hello", 0, 5, "**", "**", "text")).toEqual({
      value: "**hello**",
      start: 2,
      end: 7,
    });
    expect(insertBlock("before", 6, 6, "after").value).toBe(
      "before\n\nafter",
    );
  });

  it("replaces only the selected diagram and preserves quote and list indentation", () => {
    const source = "Before\n\n> 1. ~~~mermaid\n>    flowchart TD\n>      A --> B\n>    ~~~\n\nAfter";
    const selection = source.indexOf("A --> B");
    const block = selectedMarkdownFence(source, selection, selection, "mermaid", 1);
    expect(block?.source).toBe("flowchart TD\n  A --> B");
    const replaced = block!.replace("sequenceDiagram\n  A->>B: Done").value;
    expect(replaced).toBe("Before\n\n> 1. ~~~mermaid\n>    sequenceDiagram\n>      A->>B: Done\n>    ~~~\n\nAfter");
    expect(renderMarkdown(replaced)).toContain('<code class="language-mermaid">sequenceDiagram');
    expect(block!.remove().value).toBe("Before\n\nAfter");
    expect(selectedMarkdownFence(source, 0, selection, "mermaid", 1)).toBeNull();
  });

  it("preserves the list marker when deleting a diagram followed by content in its item", () => {
    const source = "> 1. ~~~mermaid\n>    flowchart TD\n>    ~~~\n>    \n>    Keep this\n> 2. Next item";
    const position = source.indexOf("flowchart TD");
    const result = selectedMarkdownFence(source, position, position, "mermaid", 1)?.remove();
    expect(result?.value).toBe("> 1.\n>    Keep this\n> 2. Next item");
    expect(renderMarkdown(result!.value)).toContain("<li>Keep this</li>\n<li>Next item</li>");
  });

  it("preserves an outer list item when its child item only contains a diagram", () => {
    const source = "- - ```mermaid\n    flowchart TD\n    ```\n\n  Keep this\n- Next item";
    const position = source.indexOf("flowchart TD");
    expect(selectedMarkdownFence(source, position, position, "mermaid", 1)?.remove().value)
      .toBe("-\n  Keep this\n- Next item");
  });

  it.each([
    ["Before\n```mermaid\nflowchart TD\n```\n---", "Before\n\n---"],
    ["> Before\n> ```mermaid\n> flowchart TD\n> ```\n> After", "> Before\n>\n> After"],
  ])("keeps a block boundary when deleting a diagram between adjacent Markdown blocks", (source, expected) => {
    const position = source.indexOf("flowchart TD");
    expect(selectedMarkdownFence(source, position, position, "mermaid", 1)?.remove().value).toBe(expected);
  });

  it("keeps embedded fence markers inside diagram source", () => {
    const source = markdownFence('flowchart TD\n  A["```"] --> B', "mermaid");
    expect(source).toBe('````mermaid\nflowchart TD\n  A["```"] --> B\n````');
    const position = source.indexOf("flowchart");
    expect(selectedMarkdownFence(source, position, position, "mermaid", 1)?.source).toBe('flowchart TD\n  A["```"] --> B');
  });

  it("renders safe Markdown without enabling raw HTML", () => {
    const html = renderMarkdown("<script>alert(1)</script>\n\n**safe**");
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
    expect(html).toContain("<strong>safe</strong>");
  });
});
