import { Anchor, Badge, Button, Group, Text, VisuallyHidden } from "@mantine/core";
import { useContext } from "react";
import { Link, useLocation } from "react-router";
import { AppliedButton } from "./AppliedButton";
import { age, salary, since, workModes } from "./format";
import { type Job, RuleOutcome } from "./gen/rexxar/job/v1/job_pb";
import { type Rule, RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import { AppliedContext } from "./JobDecide";
import { keepPlace } from "./listPlace";
import { CompanyInitial, FitMark, SeverityMark } from "./marks";
import { openRow } from "./openRow";
import { PostingLink } from "./PostingLink";
import { RowsContext } from "./rowsContext";
import { describe, ruleName } from "./ruleDraft";
import { ScoreMark } from "./ScoreMark";
import { StarButton } from "./StarButton";
import { useSwipe } from "./useSwipe";

const NEW_FOR = 3 * 24 * 60 * 60 * 1000;
// The id of the shipped rule that finds a "competitive salary" without a range.
const NO_SALARY_FLAG = "competitive-salary";

// rules are the Rules that gave the Score, in the order of the matches. They are
// undefined when no Rule Set applies.
type Props = {
  job: Job;
  rules: Rule[] | undefined;
  busy: boolean;
  // The row is on its way out of the list.
  leaving?: boolean;
  // Why the last action on this Job failed.
  error: string | undefined;
  onIgnore: (ignored: boolean) => void;
  onUnshortlist?: () => void;
};

export function JobCard({ job, rules, busy, leaving, error, onIgnore, onUnshortlist }: Props) {
  const rows = useContext(RowsContext);
  const title = job.title || "Untitled posting";
  const swipe = useSwipe(
    !rows.split && !busy,
    () => !job.ignored && onIgnore(true),
    () => !job.starred && rows.onShortlist(job),
  );
  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard opens the Job with the title link
    <article
      className={["job", (job.ignored || job.closed) && "faded", leaving && "leaving"]
        .filter(Boolean)
        .join(" ")}
      data-job={String(job.id)}
      onClick={openRow}
      aria-current={rows.split && rows.selected === job.id ? "true" : undefined}
      {...swipe}
    >
      <ScoreMark score={job.score} rules={rules} />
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
        <CardActions
          job={job}
          title={title}
          busy={busy}
          onIgnore={onIgnore}
          onUnshortlist={onUnshortlist}
        />
      )}
    </article>
  );
}

// The buttons of a row.
function CardActions({
  job,
  title,
  busy,
  onIgnore,
  onUnshortlist,
}: Pick<Props, "job" | "busy" | "onIgnore" | "onUnshortlist"> & { title: string }) {
  const onApplied = useContext(AppliedContext);
  const word = job.ignored ? "Bring back" : "Not for me";
  return (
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
      <AppliedButton job={job} onChanged={(applied) => onApplied(job, applied)} />
    </Group>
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
      {job.applied && (
        <Badge size="xs" color="teal" variant="light">
          Applied
        </Badge>
      )}
      {job.closed && (
        <Badge size="xs" color="gray">
          Closed
        </Badge>
      )}
      {split && job.starred && <Badge size="xs">★ Shortlisted</Badge>}
      <FitMark fit={job.fit} />
      <Text span size="sm" fw={500}>
        <CompanyInitial name={job.companyName} />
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

// The line of facts that follows the Company.
export function detailsOf(job: Job) {
  return [
    job.ignored && "Not for me",
    job.companyDisabled && "Company disabled",
    job.department,
    job.locations.join("; "),
    workModes[job.workMode],
    salary(job) || (job.redFlags.some((flag) => flag.id === NO_SALARY_FLAG) && "Salary not listed"),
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
      ? `${points} ${ruleName(rule)}${unknown ? " ?" : ""}`
      : `? ${ruleName(rule)}`;
    // A named chip still tells what the Rule matches.
    const help = [rule.name && describe(rule), unknown && "Unknown: the Job lacks the data"];
    return [{ i, unknown, text, help: help.filter(Boolean).join(". ") || undefined }];
  });

  if (chips.length === 0) return null;
  return (
    <ul className="line plain-list" aria-label="Rule matches">
      {chips.map(({ i, unknown, text, help }) => (
        <Badge
          key={i}
          component="li"
          classNames={{ root: "chip", label: "chip-label" }}
          size="sm"
          variant={unknown ? "outline" : "light"}
          color="gray"
          tt="none"
          fw={500}
          title={help}
        >
          {text}
        </Badge>
      ))}
    </ul>
  );
}

// A row has no room for the quote, which the Job page shows. That a salary range
// is missing is a fact of the Job and not a warning, so it is in the details.
function RedFlags({ flags }: { flags: Job["redFlags"] }) {
  const shown = flags.filter((flag) => flag.id !== NO_SALARY_FLAG);
  if (shown.length === 0) return null;
  return (
    <ul className="line plain-list" aria-label="Red Flags">
      {shown.map((flag) => (
        <li key={flag.id} className={`flag flag-${flag.severity}`}>
          <SeverityMark
            severity={flag.severity}
            size="xs"
            variant={flag.severity === "warn" ? "outline" : "light"}
          />
          <VisuallyHidden>:</VisuallyHidden> {flag.reason}
        </li>
      ))}
    </ul>
  );
}
