import { Button } from "@mantine/core";
import { createContext, useContext } from "react";
import { AppliedButton } from "./AppliedButton";
import type { Job } from "./gen/rexxar/job/v1/job_pb";
import { PostingLink } from "./PostingLink";
import { StarButton } from "./StarButton";

// Tells the list that a Job was marked Applied or not, so that it can offer Undo.
// The job is the one from before the change.
export const AppliedContext = createContext<(job: Job, applied: boolean) => void>(() => {});

type Props = {
  job: Job;
  // A bar under the thumb, as a phone has it.
  bar?: boolean;
  busy: boolean;
  onIgnore: (ignored: boolean) => void;
  onStar: (starred: boolean) => void;
  // Replaces the Applied handler of the list around.
  onApply?: (applied: boolean) => void;
};

// The decisions on one Job.
export function JobDecide({ job, bar, busy, onIgnore, onStar, onApply }: Props) {
  const listApplied = useContext(AppliedContext);
  const title = job.title || "Untitled posting";
  const word = job.ignored ? "Bring back" : "Not for me";
  const shortlist = <StarButton job={job} onChanged={onStar} />;
  const applied = (
    <AppliedButton job={job} onChanged={(now) => (onApply ?? ((a) => listApplied(job, a)))(now)} />
  );
  const ignore = (
    <Button disabled={busy} aria-label={`${word}: ${title}`} onClick={() => onIgnore(!job.ignored)}>
      {word}
    </Button>
  );
  const posting = <PostingLink url={job.url} title={title} label={bar ? "Posting" : undefined} />;
  return (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset is for form fields
    <div role="group" aria-label="Decide" className={bar ? "thumbbar" : "decide"}>
      {bar ? (
        <>
          {ignore}
          {posting}
          {shortlist}
          {applied}
        </>
      ) : (
        <>
          {shortlist}
          {applied}
          {ignore}
          {posting}
        </>
      )}
    </div>
  );
}
