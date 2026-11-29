import { enhanceContentTables } from "./content-tables";
import { enhanceCodeBlocks } from "./enhance-code-blocks";
import { enhanceMath } from "./render-math";

export const markdownPresentationClasses = {
  post: "typeset gf-prose typeset-forum gf-prose-post",
  announcement: "typeset gf-prose typeset-announcement gf-prose-announcement",
};

export function enhanceMarkdownContent(root: HTMLElement) {
  const stopTables = enhanceContentTables(root);
  const stopCode = enhanceCodeBlocks(root);
  const stopMath = enhanceMath(root);
  return () => {
    stopTables();
    stopCode();
    stopMath();
  };
}
