// Where the user was in the Job list when they opened a Job, so that the way
// back ends at the same place.
import { type RefObject, useLayoutEffect } from "react";
import { useLocation, useNavigationType } from "react-router";
import { focusRow } from "./rowFocus";

type Place = { search: string; scroll: number; job: bigint };

let place: Place | undefined;

export function keepPlace(next: Place) {
  place = next;
}

// ready says that the rows are on the screen.
export function useListPlace(list: RefObject<HTMLElement | null>, ready: boolean) {
  const { search, state } = useLocation();
  // "POP" is the back button of the browser.
  const returning = useNavigationType() === "POP" || state?.back === true;
  useLayoutEffect(() => {
    if (!ready) return;
    // A list that is opened anew makes the kept place out of date.
    if (!returning) place = undefined;
    if (place?.search !== search) return;
    window.scrollTo(0, place.scroll);
    focusRow(list.current, [place.job]);
    place = undefined;
  }, [ready, returning, search, list]);
}
