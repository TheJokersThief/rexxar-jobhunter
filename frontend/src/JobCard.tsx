import { Anchor, Badge, Button, Group, Text, VisuallyHidden } from "@mantine/core";
import { useContext } from "react";
import { Link, useLocation } from "react-router";
import { age, salary, severityColors, since, workModes } from "./format";
import { type Job, RuleOutcome } from "./gen/rexxar/job/v1/job_pb";
import { type Rule, RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import { keepPlace } from "./listPlace";
import { PostingLink } from "./PostingLink";
import { RowsContext } from "./rowsContext";
import { describe } from "./ruleDraft";
import { StarButton } from "./StarButton";
import { useSwipe } from "./useSwipe";

const NEW_FOR = 3 * 24 * 60 * 60 * 1000;

// rules are the Rules that gave the Score, in the order of the matches. They are
// undefined when no Rule Set applies.
type Props = {
  job: Job;
  rules: Rule[] | undefined;
  busy: boolean;
  // Why the last action on this Job failed.
  error: string | undefined;
  onIgnore: (ignored: boolean) => void;
  onUnshortlist?: () => void;
};

export function JobCard({ job, rules, busy, error, onIgnore, onUnshortlist }: Props) {
  const rows = useContext(RowsContext);
  const title = job.title || "Untitled posting";
  const swipe = useSwipe(
    !rows.split && !busy,
    () => !job.ignored && onIgnore(true),
    () => !job.starred && rows.onShortlist(job),
  );
  const word = job.ignored ? "Bring back" : "Not for me";
  return (
    <article
      className={job.ignored || job.closed ? "job faded" : "job"}
      data-job={String(job.id)}
      aria-current={rows.split && rows.selected === job.id ? "true" : undefined}
      {...swipe}
    >
      <span className="score" title={rules ? "Score" : "No Rule Set gives a Score yet"}>
        {rules ? (
          String(job.score)
        ) : (
          <>
            <VisuallyHidden>Score </VisuallyHidden>–
          </>
        )}
      </span>
      <div className="job-body">
        <Headline job={job} title={title} rules={rules} />
        <RuleMatches job={job} rules={rules} />
        <RedFlags flags={job.redFlags} />
        {error !== undefined && (
          <Text role="alert" size="xs" c="red">
            {error}
          </Text>
        )}
      </div>
      {/* The reading pane has the buttons of a wide window. */}
      {!rows.split && (
        <Group gap="xs" className="actions">
          <Button
            size="compact-xs"
            variant="subtle"
            color="gray"
            disabled={busy}
            aria-label={`${word}: ${title}`}
            onClick={() => onIgnore(!job.ignored)}
          >
            {word}
          </Button>
          <PostingLink url={job.url} title={title} />
          <StarButton job={job} onChanged={(starred) => !starred && onUnshortlist?.()} />
        </Group>
      )}
    </article>
  );
}

// The title, the marks and the facts of a Job.
function Headline({ job, title, rules }: Pick<Props, "job" | "rules"> & { title: string }) {
  const { split } = useContext(RowsContext);
  // A saved Rule Set says what is New. Without a Rule Set it is the recent Jobs.
  const isNew = rules ? job.isNew : job.firstSeenTime && since(job.firstSeenTime) <= NEW_FOR;
  return (
    <div className="line">
      <h3 className="job-title">
        <JobLink job={job} title={title} />
      </h3>
      {isNew && <Badge size="xs">New</Badge>}
      {job.closed && (
        <Badge size="xs" color="gray">
          Closed
        </Badge>
      )}
      {split && job.starred && <Badge size="xs">★ Shortlisted</Badge>}
      <Text span size="sm" fw={500}>
        {job.companyName}
      </Text>
      <Text span size="sm" c="dimmed">
        {detailsOf(job).join(" · ")}
      </Text>
    </div>
  );
}

// Selects the Job for the reading pane, or opens its page.
function JobLink({ job, title }: { job: Job; title: string }) {
  const { pathname, search } = useLocation();
  const { split, queue } = useContext(RowsContext);
  const params = new URLSearchParams(search);
  if (split) params.set("job", String(job.id));
  else params.delete("job");
  return (
    <Anchor
      component={Link}
      to={{ pathname: split ? pathname : `/jobs/${job.id}`, search: params.toString() }}
      replace={split}
      state={split ? undefined : { from: pathname, queue }}
      inherit
      c="inherit"
      onClick={(event) => {
        // These open the Job in another tab or window, and the list stays.
        if (split || event.metaKey || event.ctrlKey || event.shiftKey) return;
        keepPlace({ list: pathname + search, scroll: window.scrollY, job: job.id });
      }}
    >
      {title}
    </Anchor>
  );
}

// The line below the title, after the Company.
function detailsOf(job: Job) {
  return [
    job.ignored && "Not for me",
    job.companyDisabled && "Company disabled",
    job.department,
    job.locations.join("; "),
    workModes[job.workMode],
    salary(job),
    job.ageBasisTime && age(job.ageBasisTime),
  ].filter(Boolean);
}

// The weight Rules that changed the Score or could not tell.
function RuleMatches({ job, rules }: Pick<Props, "job" | "rules">) {
  const chips = job.matches.flatMap((match, i) => {
    const rule = rules?.[i];
    const unknown = match.outcome === RuleOutcome.UNKNOWN;
    if (rule?.kind !== RuleKind.WEIGHT || (!unknown && match.points === 0)) return [];
    const points = match.points > 0 ? `+${match.points}` : String(match.points);
    const text = match.points
      ? `${points} ${describe(rule)}${unknown ? " ?" : ""}`
      : `? ${describe(rule)}`;
    return [{ i, unknown, text }];
  });

  if (chips.length === 0) return null;
  return (
    <ul className="line plain-list" aria-label="Rule matches">
      {chips.map(({ i, unknown, text }) => (
        <Badge
          key={i}
          component="li"
          classNames={{ root: "chip", label: "chip-label" }}
          size="sm"
          variant={unknown ? "outline" : "light"}
          color="gray"
          tt="none"
          fw={500}
          title={unknown ? "Unknown: the Job lacks the data" : undefined}
        >
          {text}
        </Badge>
      ))}
    </ul>
  );
}

function RedFlags({ flags }: { flags: Job["redFlags"] }) {
  if (flags.length === 0) return null;
  return (
    <ul className="plain-list" aria-label="Red Flags">
      {flags.map((flag) => (
        // The quote wraps in full, so that no word is cut.
        <li key={flag.id} className={`flag flag-${flag.severity}`}>
          <Badge size="xs" variant="light" color={severityColors[flag.severity] ?? "gray"}>
            {flag.severity}
          </Badge>
          <VisuallyHidden>:</VisuallyHidden> {flag.reason}{" "}
          <Text component="q" size="xs" c="dimmed" inherit={false}>
            {flag.evidence}
          </Text>
        </li>
      ))}
    </ul>
  );
}
