import { Link } from "react-router";
import { JobCard } from "./JobCard";
import { type JobsUrl, pageSearch } from "./jobsUrl";
import type { JobActions } from "./useJobActions";
import type { JobList } from "./useJobList";
import type { RuleSetChoice } from "./useRuleSetChoice";

const ADD_COMPANY = `curl -X POST http://127.0.0.1:8080/rexxar.company.v1.CompanyService/AddCompany \\
  -H 'Content-Type: application/json' \\
  -d '{"url": "https://boards.greenhouse.io/<slug>"}'`;

function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div role="alert">
      <p>{message}</p>
      <button type="button" onClick={onRetry}>
        Retry
      </button>
    </div>
  );
}

export function RuleSetError({ sets }: { sets: RuleSetChoice["sets"] }) {
  if (!sets.error) return null;
  return (
    <LoadError
      message={`Cannot load Rule Sets: ${sets.error.message}`}
      onRetry={() => sets.refetch()}
    />
  );
}

type Props = {
  url: JobsUrl;
  choice: RuleSetChoice;
  list: JobList;
  actions: JobActions;
};

function Empty({ paged, filtered }: { paged: boolean; filtered: boolean }) {
  if (paged) return <p>No Jobs on this page</p>;
  if (filtered) return <p>No Jobs match these Rules</p>;
  return (
    <div className="empty">
      <p>No Jobs yet</p>
      <p>
        Add a Company with a Greenhouse, Lever or Ashby job board. Its Jobs show here after the
        first Poll; reload the page to see them.
      </p>
      <pre>{ADD_COMPANY}</pre>
    </div>
  );
}

export function JobResults({ url, choice, list, actions }: Props) {
  const { selected, broken } = choice;
  const { jobs, response, scored, rules } = list;
  if (broken && selected) {
    return (
      <div role="alert">
        <p>
          The Rule Set "{selected.name}" does not load: {broken}
        </p>
        <button type="button" disabled={actions.busy} onClick={() => actions.remove(selected)}>
          Delete Rule Set
        </button>
      </div>
    );
  }
  if (jobs.error) {
    return (
      <LoadError
        message={`Cannot load Jobs: ${jobs.error.message}`}
        onRetry={() => jobs.refetch()}
      />
    );
  }
  if (!response) return <p>Loading Jobs…</p>;
  if (response.jobs.length === 0) {
    return <Empty paged={url.trail.length > 0} filtered={rules.length > 0} />;
  }
  return (
    <div className="cards">
      {response.jobs.map((job) => (
        <JobCard
          key={String(job.id)}
          job={job}
          rules={scored ? rules : undefined}
          busy={actions.busy}
          onIgnore={(ignored) => actions.setIgnored(job.id, ignored)}
        />
      ))}
    </div>
  );
}

export function Pages({ url, next }: { url: JobsUrl; next: string | undefined }) {
  const { params, trail } = url;
  return (
    <nav aria-label="Pages">
      {trail.length > 0 && (
        <Link to={{ search: pageSearch(params, trail.slice(0, -1)) }}>Previous</Link>
      )}
      {next && <Link to={{ search: pageSearch(params, [...trail, next]) }}>Next</Link>}
    </nav>
  );
}
