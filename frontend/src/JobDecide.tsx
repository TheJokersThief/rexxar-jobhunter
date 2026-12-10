import { Button } from "@mantine/core";
import type { Job } from "./gen/rexxar/job/v1/job_pb";
import { PostingLink } from "./PostingLink";
import { StarButton } from "./StarButton";

type Props = {
  job: Job;
  // A bar under the thumb, as a phone has it.
  bar?: boolean;
  busy: boolean;
  onIgnore: (ignored: boolean) => void;
  onStar: (starred: boolean) => void;
};

// The decisions on one Job.
export function JobDecide({ job, bar, busy, onIgnore, onStar }: Props) {
  const title = job.title || "Untitled posting";
  const word = job.ignored ? "Bring back" : "Not for me";
  const shortlist = <StarButton job={job} onChanged={onStar} />;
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
        </>
      ) : (
        <>
          {shortlist}
          {ignore}
          {posting}
        </>
      )}
    </div>
  );
}
