import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import { type Job, RuleOutcome } from "./gen/rexxar/job/v1/job_pb";
import { type Rule, RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import { describe } from "./ruleDraft";

const DAY = 24 * 60 * 60 * 1000;
const NEW_FOR = 3 * DAY;
// "unknown" is not shown.
const workModes: Record<string, string> = { onsite: "On-site", hybrid: "Hybrid", remote: "Remote" };

// rules are the Rules that gave the Score, in the order of the matches. They are
// undefined when no Rule Set applies.
type Props = {
  job: Job;
  rules: Rule[] | undefined;
  busy: boolean;
  onIgnore: (ignored: boolean) => void;
};

export function JobCard({ job, rules, busy, onIgnore }: Props) {
  const title = job.title || "Untitled posting";
  const details = [
    job.closed && "Closed",
    job.ignored && "Ignored",
    job.companyDisabled && "Company disabled",
    job.companyName,
    job.department,
    job.locations.join("; "),
    workModes[job.workMode],
    salary(job),
    job.ageBasisTime && `${Math.floor(since(job.ageBasisTime) / DAY)}d old`,
  ].filter(Boolean);
  const href = webUrl(job.url);
  // A saved Rule Set says what is New. Without a Rule Set it is the recent Jobs.
  const isNew = rules ? job.isNew : job.firstSeenTime && since(job.firstSeenTime) <= NEW_FOR;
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

  return (
    <article className="card">
      <div className="card-head">
        <h3>
          {isNew && <span className="badge">New</span>}{" "}
          {href ? (
            <a href={href} target="_blank" rel="noopener noreferrer">
              {title}
            </a>
          ) : (
            title
          )}
        </h3>
        <span className="score" title={rules ? "Score" : "No Rule Set gives a Score yet"}>
          {rules ? String(job.score) : "Score –"}
        </span>
      </div>
      <p>{details.join(" · ")}</p>
      {chips.length > 0 && (
        <ul className="chips" aria-label="Rule matches">
          {chips.map(({ i, unknown, text }) => (
            <li
              key={i}
              className={unknown ? "chip unknown" : "chip"}
              title={unknown ? "Unknown: the Job lacks the data" : undefined}
            >
              {text}
            </li>
          ))}
        </ul>
      )}
      {job.redFlags.length > 0 && (
        <ul className="flags" aria-label="Red Flags">
          {job.redFlags.map((flag) => (
            <li key={flag.id} className={`flag flag-${flag.severity}`}>
              <strong>{flag.severity}</strong>: {flag.reason} <q>{flag.evidence}</q>
            </li>
          ))}
        </ul>
      )}
      <button
        type="button"
        disabled={busy}
        aria-label={`${job.ignored ? "Un-ignore" : "Ignore"} ${title}`}
        onClick={() => onIgnore(!job.ignored)}
      >
        {job.ignored ? "Un-ignore" : "Ignore"}
      </button>
    </article>
  );
}

// Clamped at zero because a board's clock can be ahead of this one.
function since(time: Timestamp) {
  return Math.max(0, Date.now() - timestampDate(time).getTime());
}

// The url comes from a job board, so a "javascript:" url must never be a link.
// The parsed form is returned because the browser would resolve a url such as
// "https:jobs/1" against this page.
function webUrl(url: string) {
  const parsed = URL.parse(url);
  return parsed?.protocol === "http:" || parsed?.protocol === "https:" ? parsed.href : undefined;
}

function salary({ salaryMin, salaryMax, salaryCurrency }: Job) {
  if (salaryMin === undefined || salaryMax === undefined) return "";
  // Intl throws on a currency code that is not three letters.
  const currency: Intl.NumberFormatOptions = /^[a-z]{3}$/i.test(salaryCurrency)
    ? { style: "currency", currency: salaryCurrency }
    : {};
  const format = new Intl.NumberFormat(undefined, { ...currency, maximumFractionDigits: 0 });
  // formatRange marks equal bounds as approximate ("~$5"), but the amount is exact.
  return salaryMin === salaryMax
    ? format.format(salaryMin)
    : format.formatRange(salaryMin, salaryMax);
}
