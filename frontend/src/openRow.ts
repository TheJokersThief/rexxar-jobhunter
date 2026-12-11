// A click anywhere on a row of Jobs opens the Job, as a click on its title does.
// The title stays the only link to the Job, for the keyboard and screen readers.
import type { MouseEvent } from "react";

export function openRow(event: MouseEvent<HTMLElement>) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  // A control keeps its own action.
  if ((event.target as Element).closest("a, button, input, select, textarea, label")) return;
  // The user dragged to select text.
  if (window.getSelection()?.isCollapsed === false) return;
  // The title comes first in a row.
  const title = event.currentTarget.querySelector("a");
  title?.focus({ preventScroll: true });
  title?.click();
}
