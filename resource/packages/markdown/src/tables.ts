type MarkdownTableCell = { colspan: number; rowspan: number; text: string; hasRichContent: boolean };

export function compactMarkdownTableColumns(rows: MarkdownTableCell[][]) {
  // Cell indexes do not represent visual columns when any row contains spans.
  if (rows.some(row => row.some(cell => cell.colspan !== 1 || cell.rowspan !== 1))) return [];
  return (rows[0] ?? []).flatMap((_, column) => rows.every(row => {
    const cell = row[column];
    return cell && !cell.hasRichContent && cell.text.trim().length <= 6;
  }) ? [column] : []);
}

export function createMarkdownTableFrame(table: HTMLTableElement) {
  const document = table.ownerDocument;
  const shell = document.createElement("div");
  shell.className = "gf-table-shell";
  const viewport = document.createElement("div");
  viewport.className = "gf-table-scroll";
  table.before(shell);
  shell.append(viewport);
  viewport.append(table);

  const updateScroll = () => {
    const overflow = viewport.scrollWidth > viewport.clientWidth + 1;
    const tabIndex = overflow ? 0 : -1;
    const left = String(overflow && viewport.scrollLeft > 1);
    const right = String(overflow && viewport.scrollLeft + viewport.clientWidth < viewport.scrollWidth - 1);
    if (viewport.getAttribute("tabindex") !== String(tabIndex)) viewport.tabIndex = tabIndex;
    if (shell.dataset.scrollLeft !== left) shell.dataset.scrollLeft = left;
    if (shell.dataset.scrollRight !== right) shell.dataset.scrollRight = right;
  };
  const refresh = () => {
    const headings = table.tHead?.querySelectorAll("th") ?? Array.from(table.rows[0]?.cells ?? []).filter(cell => cell.tagName === "TH");
    const label = Array.from(headings, cell => cell.textContent?.trim()).filter(Boolean).join(" · ");
    if (label && viewport.getAttribute("aria-label") !== label) {
      viewport.setAttribute("role", "region");
      viewport.setAttribute("aria-label", label);
    } else if (!label && viewport.hasAttribute("aria-label")) {
      viewport.removeAttribute("role");
      viewport.removeAttribute("aria-label");
    }
    updateScroll();
  };

  viewport.addEventListener("scroll", updateScroll, { passive: true });
  const observer = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(updateScroll);
  observer?.observe(viewport);
  observer?.observe(table);
  refresh();
  return {
    shell,
    refresh,
    destroy() {
      observer?.disconnect();
      viewport.removeEventListener("scroll", updateScroll);
    },
  };
}
