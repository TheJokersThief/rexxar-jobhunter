import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import { Anchor, Badge, Button, Group, Text, VisuallyHidden } from "@mantine/core";
import { Link, useLocation } from "react-router";
import { salary, severityColors, workModes } from "./format";
import { type Job, RuleOutcome } from "./gen/rexxar/job/v1/job_pb";
import { type Rule, RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import { keepPlace } from "./listPlace";
import { PostingLink } from "./PostingLink";
import { describe } from "./ruleDraft";
import { StarButton } from "./StarButton";

const DAY = 24 * 60 * 60 * 1000;
const NEW_FOR = 3 * DAY;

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
  const { pathname, search } = useLocation();
  const title = job.title || "Untitled posting";
  const details = detailsOf(job);
  // A saved Rule Set says what is New. Without a Rule Set it is the recent Jobs.
  const isNew = rules ? job.isNew : job.firstSeenTime && since(job.firstSeenTime) <= NEW_FOR;
  return (
    <article className={job.ignored || job.closed ? "job faded" : "job"} data-job={String(job.id)}>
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
        <div className="line">
          <h3 className="job-title">
            <Anchor
              component={Link}
              to={{ pathname: `/jobs/${job.id}`, search }}
              state={{ from: pathname }}
              inherit
              c="inherit"
              onClick={(event) => {
                // These open the Job in another tab or window, and the list stays.
                if (event.metaKey || event.ctrlKey || event.shiftKey) return;
                keepPlace({ list: pathname + search, scroll: window.scrollY, job: job.id });
              }}
            >
              {title}
            </Anchor>
          </h3>
          {isNew && <Badge size="xs">New</Badge>}
          {job.closed && (
            <Badge size="xs" color="gray">
              Closed
            </Badge>
          )}
          <Text span size="sm" fw={500}>
            {job.companyName}
          </Text>
          <Text span size="sm" c="dimmed">
            {details.join(" · ")}
          </Text>
        </div>
        <RuleMatches job={job} rules={rules} />
        <RedFlags flags={job.redFlags} />
        {error !== undefined && (
          <Text role="alert" size="xs" c="red">
            {error}
          </Text>
        )}
      </div>
      <Group gap="xs" className="actions">
        <PostingLink url={job.url} title={title} />
        <Button
          size="compact-xs"
          variant="subtle"
          color="gray"
          disabled={busy}
          aria-label={`${job.ignored ? "Un-ignore" : "Ignore"} ${title}`}
          onClick={() => onIgnore(!job.ignored)}
        >
          {job.ignored ? "Un-ignore" : "Ignore"}
        </Button>
        <StarButton job={job} onRemoved={onUnshortlist} />
      </Group>
    </article>
  );
}

// The line below the title, after the Company.
function detailsOf(job: Job) {
  return [
    job.ignored && "Ignored",
    job.companyDisabled && "Company disabled",
    job.department,
    job.locations.join("; "),
    workModes[job.workMode],
    salary(job),
    job.ageBasisTime && age(Math.floor(since(job.ageBasisTime) / DAY)),
  ].filter(Boolean);
}

function age(days: number) {
  if (days === 0) return "today";
  return days === 1 ? "1 day ago" : `${days} days ago`;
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

// Clamped at zero because a board's clock can be ahead of this one.
function since(time: Timestamp) {
  return Math.max(0, Date.now() - timestampDate(time).getTime());
}
