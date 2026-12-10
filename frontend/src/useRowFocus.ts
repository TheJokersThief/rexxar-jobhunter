// Moves the keyboard focus after an action on a row, which can take the row away.
import { type RefObject, useEffect, useState } from "react";
import { focusRow } from "./rowFocus";

export function useRowFocus(
  list: RefObject<HTMLElement | null>,
  toast: RefObject<HTMLElement | null>,
) {
  const [wanted, setWanted] = useState<{ jobs: bigint[]; follow: boolean }>();
  // An effect, so that the rows of the new list are on the screen.
  useEffect(() => {
    if (!wanted) return;
    setWanted(undefined);
    const now = document.activeElement;
    // The user can be somewhere else by now.
    const lost = now === document.body;
    // follow takes the focus from any row, not only from the wanted one.
    const onRow =
      list.current?.contains(now) &&
      (wanted.follow || now?.closest(`[data-job="${wanted.jobs[0]}"]`));
    if (lost || onRow || toast.current?.contains(now)) {
      focusRow(list.current, wanted.jobs);
    }
  }, [wanted, list, toast]);
  // The query cache tells React about new data in a timeout of its own.
  return (jobs: bigint[], follow = false) => void setTimeout(() => setWanted({ jobs, follow }));
}
