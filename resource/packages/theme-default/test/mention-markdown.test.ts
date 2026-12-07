import { describe, expect, it } from "vitest";
import { sourceMentionQuery, renderMarkdown, parseExtensionHeader, visualMarkdownRestriction } from "@gooseforum/markdown";
import { parseVisualMarkdown, serializeVisualMarkdown } from "../src/site/editor/visual-markdown-schema";
import fixtures from "../../../../testdata/markdown-extensions/mentions.json";

describe("forum mention syntax", () => {
  for(const fixture of fixtures)it(`shared fixture: ${fixture.name}`,()=>{
    const html=renderMarkdown(fixture.source,fixture.version as 0|1);
    expect(html.match(/data-mention-user=/g)?.length??0).toBe(fixture.mentions);
    for(const unexpected of fixture.notContains??[])expect(html).not.toContain(unexpected);
  });
  it("only suggests mentions where the source accepts a mention node", () => {
    for (const source of ["`@ali`", "```js\n@ali\n```", "[@ali](/profile)", "[profile](/u/@ali)", "name@ali"]) {
      expect(sourceMentionQuery(source, source.indexOf("@ali") + 4)).toBeNull();
    }
    expect(sourceMentionQuery("你好 @ali", 7)?.query).toBe("ali");
  });
  const mention='[mention user="9007199254740993"]@alice[/mention]';
  it("keeps stable IDs through visual editing", () => {
    const doc=parseVisualMarkdown(`你好 **${mention}**。`);
    expect(serializeVisualMarkdown(doc)).toContain(mention);
    expect(renderMarkdown(mention)).toContain('href="/u/9007199254740993"');
  });
  it("does not interpret legacy source or protected Markdown contexts", () => {
    for(const source of [mention,`\`${mention}\``,`\\${mention}`,`[${mention}](/url)`,`<span>${mention}</span>`]) {
      const version=source===mention?0:1;
      expect(renderMarkdown(source,version)).not.toContain('data-mention-user=');
    }
  });
  it("keeps unsupported tags in source mode", () => {
    expect(visualMarkdownRestriction('[future key="123"]unknown[/future]')).toBe("unsupported-syntax");
    expect(visualMarkdownRestriction('[mention user="123"]@alice[/mention]')).toBeNull();
    expect(visualMarkdownRestriction('[mention user="123"]@alice[/mention]', 0)).toBe("unsupported-syntax");
    expect(visualMarkdownRestriction('[mention user="bad"]@alice[/mention]')).toBe("unsupported-syntax");
  });
  it("validates the common attribute grammar",()=>{
    expect(parseExtensionHeader('[note text="a\\"b\\]c"]')?.attributes.text).toBe('a"b]c');
    expect(parseExtensionHeader('[note text="a" text="b"]')).toBeNull();
    expect(renderMarkdown('[mention user="18446744073709551616"]@alice[/mention]')).not.toContain('data-mention-user=');
  });
});
