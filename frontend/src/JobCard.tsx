import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { Job } from "./gen/rexxar/job/v1/job_pb";

const DAY = 24 * 60 * 60 * 1000;
const NEW_FOR = 3 * DAY;
// "unknown" is not shown.
const workModes: Record<string, string> = { onsite: "On-site", hybrid: "Hybrid", remote: "Remote" };

export function JobCard({ job }: { job: Job }) {
  const title = job.title || "Untitled posting";
  const details = [
    job.companyName,
    job.department,
    job.locations.join("; "),
    workModes[job.workMode],
    salary(job),
    job.ageBasisTime && `${Math.floor(since(job.ageBasisTime) / DAY)}d old`,
  ].filter(Boolean);
  const href = webUrl(job.url);

  return (
    <article className="card">
      <div className="card-head">
        <h3>
          {job.firstSeenTime && since(job.firstSeenTime) <= NEW_FOR && (
            <span className="badge">New</span>
          )}{" "}
          {href ? (
            <a href={href} target="_blank" rel="noopener noreferrer">
              {title}
            </a>
          ) : (
            title
          )}
        </h3>
        <span className="score" title="No Rule Set gives a Score yet">
          Score –
        </span>
      </div>
      <p>{details.join(" · ")}</p>
      {job.redFlags.length > 0 && (
        <ul className="flags" aria-label="Red Flags">
          {job.redFlags.map((flag) => (
            <li key={flag.id} className={`flag flag-${flag.severity}`}>
              <strong>{flag.severity}</strong>: {flag.reason} <q>{flag.evidence}</q>
            </li>
          ))}
        </ul>
      )}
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
