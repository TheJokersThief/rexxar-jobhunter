// What the rows of a triage list need to know about the page around them.
import { createContext } from "react";
import type { Job } from "./gen/rexxar/job/v1/job_pb";

// The Jobs that a Job page steps through: the page of the list that it opened
// from, the number of Jobs before that page, and the number in all.
// unsaved says that Rules that are not saved scored the list.
export type Queue = { ids: string[]; start: number; total: number; unsaved?: boolean };

type Rows = {
  // A reading pane is beside the list.
  split: boolean;
  selected: bigint | undefined;
  queue: Queue | undefined;
  onShortlist: (job: Job) => void;
};

export const RowsContext = createContext<Rows>({
  split: false,
  selected: undefined,
  queue: undefined,
  onShortlist: () => {},
});
