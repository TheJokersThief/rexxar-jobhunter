// Focuses the title of the first of these Jobs that has a row, or else the list.
export function focusRow(list: HTMLElement | null, jobs: bigint[]) {
  const title = jobs
    .map((id) => list?.querySelector<HTMLElement>(`[data-job="${id}"] .job-title a`))
    .find(Boolean);
  (title ?? list)?.focus({ preventScroll: true });
}
