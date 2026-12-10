// The state of the Job list that lives in the URL.
import { useRef } from "react";
import { useSearchParams } from "react-router";
import { JobSort } from "./gen/rexxar/job/v1/job_pb";

const sorts: Record<string, JobSort> = {
  score: JobSort.SCORE,
  age: JobSort.AGE,
  title: JobSort.TITLE,
};

export function useJobsUrl() {
  const [params, setParams] = useSearchParams();
  // Page tokens are opaque and point only forward. The URL keeps the token of
  // each page up to this one, so Previous also works after a reload.
  const trail = params.getAll("page");
  const sortParam = params.get("sort") ?? "";
  const sort = Object.hasOwn(sorts, sortParam) ? sortParam : "score";
  // An action that ends later must change the URL of that time, not of its start.
  const latest = useRef(params);
  latest.current = params;

  return {
    params,
    trail,
    sort,
    jobSort: sorts[sort] ?? JobSort.SCORE,
    shows: (key: string) => params.get(key) === "1",
    // A change of the list starts again at its first page.
    setList: (key: string, value: string | undefined) => {
      const next = new URLSearchParams(latest.current);
      next.delete("page");
      // The Job of the reading pane can be gone from the new list.
      next.delete("job");
      if (value === undefined) next.delete(key);
      else next.set(key, value);
      setParams(next);
    },
    resetPage: () => {
      if (trail.length === 0 && !params.has("job")) return;
      const next = new URLSearchParams(params);
      next.delete("page");
      next.delete("job");
      setParams(next, { replace: true });
    },
  };
}

export type JobsUrl = ReturnType<typeof useJobsUrl>;

export function pageSearch(params: URLSearchParams, trail: string[]) {
  const search = new URLSearchParams(params);
  search.delete("page");
  search.delete("job");
  for (const token of trail) search.append("page", token);
  return search.toString();
}
