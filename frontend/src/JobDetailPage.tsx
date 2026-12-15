import { useMutation } from "@connectrpc/connect-query";
import { Anchor, Group, Text } from "@mantine/core";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import { type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { IgnoredToast } from "./IgnoredToast";
import { JobDecide } from "./JobDecide";
import { JobView } from "./JobView";
import { movePlace } from "./listPlace";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import type { Queue } from "./rowsContext";
import { useJobDetail } from "./useJobDetail";
import { useMounted } from "./useMounted";
import { useRefresh } from "./useRefresh";
import { useTitle } from "./useTitle";
import { useWide } from "./useWide";

// The last decision, which Undo takes back.
// restar: the Job was on the Shortlist when it was marked Applied.
type Offer = {
  id: bigint;
  title: string;
  what: "ignored" | "shortlisted" | "applied";
  restar?: boolean;
};

const messages = {
  ignored: (title: string) => `Marked "${title}" not for me.`,
  shortlisted: (title: string) => `Added "${title}" to your Shortlist.`,
  applied: (title: string) => `Marked "${title}" Applied.`,
};

// The lists other than All Jobs that a Job opens from.
const backTo: Record<string, string> = { "/": "Back to Inbox", "/shortlist": "Back to Shortlist" };

// The decisions on the Job page, and the way through the Jobs of its list.
function useDecisions(id: string) {
  const location = useLocation();
  const { search, state } = location;
  const navigate = useNavigate();
  const refresh = useRefresh();
  const [offer, setOffer] = useState<Offer>();
  const mounted = useMounted();
  const queue: Queue | undefined = state?.queue;
  const at = queue?.ids.indexOf(id) ?? -1;

  const go = (next: string) => {
    if (!mounted.current) return;
    movePlace(BigInt(next));
    navigate(`/jobs/${next}${search}`, { replace: true, state });
  };
  const decided = (job: Job, what: Offer["what"], restar = false) => {
    setOffer({ id: job.id, title: job.title || "Untitled posting", what, restar });
    const next = at < 0 ? undefined : queue?.ids[at + 1];
    if (next) go(next);
  };

  const ignore = useMutation(JobService.method.setJobIgnored, { onSuccess: refresh });
  const unstar = useMutation(JobService.method.setJobStarred, { onSuccess: refresh });
  const unapply = useMutation(JobService.method.setJobApplied, { onSuccess: refresh });
  const reverted = (jobId: bigint) => {
    setOffer(undefined);
    if (String(jobId) !== id) go(String(jobId));
  };

  return {
    offer,
    position: queue && at >= 0 ? `${queue.start + at + 1} of ${queue.total}` : undefined,
    busy: ignore.isPending || unstar.isPending || unapply.isPending,
    error: ignore.error ?? unstar.error ?? unapply.error,
    close: () => setOffer(undefined),
    setIgnored: (job: Job, ignored: boolean) => {
      unstar.reset();
      ignore.mutate(
        { id: job.id, ignored },
        { onSuccess: () => (ignored ? decided(job, "ignored") : setOffer(undefined)) },
      );
    },
    // The Shortlist button made the change already.
    starred: (job: Job, starred: boolean) =>
      starred ? decided(job, "shortlisted") : setOffer(undefined),
    // The Applied button made the change already.
    applied: (job: Job, applied: boolean) =>
      applied ? decided(job, "applied", job.starred) : setOffer(undefined),
    undo: ({ id: jobId, what, restar }: Offer) => {
      const done = { onSuccess: () => reverted(jobId) };
      if (what === "ignored") ignore.mutate({ id: jobId, ignored: false }, done);
      else if (what === "applied") {
        unapply.mutate(
          { id: jobId, applied: false },
          {
            onSuccess: () =>
              restar ? unstar.mutate({ id: jobId, starred: true }, done) : done.onSuccess(),
          },
        );
      } else unstar.mutate({ id: jobId, starred: false }, done);
    },
  };
}

type LoadedProps = {
  id: bigint;
  actions: (job: Job) => ReactNode;
  // Focus the title, for a Job that took the place of another one.
  focus: boolean;
  unsaved: boolean | undefined;
};

function LoadedJob({ id, actions, focus, unsaved }: LoadedProps) {
  const query = useJobDetail(id);
  const job = query.data?.job;
  useTitle(job ? job.title || "Untitled posting" : "Job");
  const heading = useRef<HTMLHeadingElement>(null);
  const loaded = job !== undefined;
  // The list can be scrolled far down, and a Job starts at its top.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, []);
  // The button that had the focus is gone, and a screen reader says the title.
  const moved = useRef(focus);
  useEffect(() => {
    if (loaded && moved.current) heading.current?.focus({ preventScroll: true });
  }, [loaded]);
  return (
    <>
      <QueryState what="the Job" query={query} missing="This job no longer exists." />
      {job && query.data && (
        <JobView
          job={job}
          detail={query.data}
          unsaved={unsaved}
          actions={actions(job)}
          headingRef={heading}
        />
      )}
    </>
  );
}

export function JobDetailPage() {
  const { id = "" } = useParams();
  // The query string is the state of the list that the Job was opened from.
  const { search, state } = useLocation();
  const from: string = state?.from ?? "/jobs";
  const decide = useDecisions(id);
  const bar = !useWide();
  // The first Job leaves the focus alone, until the user comes back to it.
  const first = useRef(id);
  const moved = useRef(false);
  if (id !== first.current) moved.current = true;
  return (
    <div className="job-page">
      <Group justify="space-between" mb="sm">
        <Anchor
          component={Link}
          to={{ pathname: from, search }}
          state={{ back: true }}
          size="sm"
          className="back"
        >
          {backTo[from] ?? "Back to Jobs"}
        </Anchor>
        {decide.position && (
          <Text size="sm" c="dimmed">
            {decide.position}
          </Text>
        )}
      </Group>
      <MutationError error={decide.error} />
      {/^\d{1,18}$/.test(id) ? (
        <LoadedJob
          key={id}
          id={BigInt(id)}
          focus={moved.current}
          unsaved={state?.queue?.unsaved}
          actions={(job) => (
            <JobDecide
              job={job}
              bar={bar}
              busy={decide.busy}
              onIgnore={(ignored) => decide.setIgnored(job, ignored)}
              onStar={(starred) => decide.starred(job, starred)}
              onApply={(applied) => decide.applied(job, applied)}
            />
          )}
        />
      ) : (
        <Text>No such Job</Text>
      )}
      <IgnoredToast
        job={decide.offer}
        message={decide.offer && messages[decide.offer.what]}
        busy={decide.busy}
        onUndo={() => decide.offer && decide.undo(decide.offer)}
        onClose={decide.close}
      />
    </div>
  );
}
