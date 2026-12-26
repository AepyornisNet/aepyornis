/**
 * Computes the list of page numbers to display in a pagination control.
 * Uses `-1` as a sentinel for ellipsis gaps.
 */
export function computeVisiblePages(current: number, total: number, maxVisible = 7): number[] {
  if (total <= maxVisible) {
    return Array.from({ length: total }, (_, i) => i + 1);
  }

  const pages: number[] = [1];
  let start = Math.max(2, current - 2);
  let end = Math.min(total - 1, current + 2);

  if (current <= 3) {
    end = Math.min(total - 1, 5);
  }

  if (current >= total - 2) {
    start = Math.max(2, total - 4);
  }

  if (start > 2) {
    pages.push(-1);
  }

  for (let i = start; i <= end; i++) {
    pages.push(i);
  }

  if (end < total - 1) {
    pages.push(-1);
  }

  if (total > 1) {
    pages.push(total);
  }

  return pages;
}
