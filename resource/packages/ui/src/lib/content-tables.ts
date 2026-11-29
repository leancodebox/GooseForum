import { compactMarkdownTableColumns, createMarkdownTableFrame } from "@gooseforum/markdown";

// Keep native table semantics; only the surrounding region scrolls.
export function enhanceContentTables(root: HTMLElement) {
  const cleanups = Array.from(root.querySelectorAll("table"), table => {
    const rows = Array.from(table.rows, row => Array.from(row.cells));
    const columns = compactMarkdownTableColumns(rows.map(row => row.map(cell => ({
      colspan: cell.colSpan,
      rowspan: cell.rowSpan,
      text: cell.textContent ?? "",
      hasRichContent: !!cell.querySelector("img, pre, br"),
    }))));
    const compactCells = rows.flatMap(row => columns.map(column => row[column]));
    compactCells.forEach(cell => cell.classList.add("gf-table-compact"));
    const frame = createMarkdownTableFrame(table);
    return () => {
      frame.destroy();
      compactCells.forEach(cell => cell.classList.remove("gf-table-compact"));
      // React may already have replaced the HTML when this effect is cleaned up.
      frame.shell.replaceWith(table);
    };
  });
  return () => cleanups.forEach(cleanup => cleanup());
}
