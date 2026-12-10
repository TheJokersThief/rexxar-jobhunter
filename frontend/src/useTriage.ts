// Ignore and its Undo, with the places of the keyboard focus and of the error.
import { type RefObject, useRef } from "react";
import type { Job } from "./gen/rexxar/job/v1/job_pb";
import type { JobActions } from "./useJobActions";
import { useRowFocus } from "./useRowFocus";

export function useTriage(
  list: RefObject<HTMLElement | null>,
  actions: JobActions,
  jobs: Job[] = [],
  // The open editor shows the errors of its own actions.
  editing = false,
) {
  const toastRef = useRef<HTMLDivElement>(null);
  const focusAfter = useRowFocus(list, toastRef);
  const row = actions.rowFailure;
  // A failed action on a Job that has no row shows above the list.
  const failure =
    row && !jobs.some((job) => job.id === row.id)
      ? row.message
      : editing
        ? undefined
        : actions.failure;

  function setIgnored(job: { id: bigint; title: string }, ignored: boolean) {
    // The row itself if it stays, else the next one, else the one before.
    const at = jobs.findIndex((other) => other.id === job.id);
    const near = at < 0 ? [] : [jobs[at + 1]?.id, jobs[at - 1]?.id];
    const wanted = [job.id, ...near.filter((id) => id !== undefined)];
    void actions.setIgnored(job, ignored).then(() => focusAfter(wanted));
  }

  function close() {
    actions.dismissIgnored();
    focusAfter([]);
  }

  return { toastRef, failure, setIgnored, close };
}
