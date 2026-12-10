import { salary, when, workModes } from "./format";
import type { Job } from "./gen/rexxar/job/v1/job_pb";

export function JobFields({ job }: { job: Job }) {
  const state = [
    job.closed ? "Closed" : "Open",
    job.ignored && "Ignored",
    job.companyDisabled && "Company disabled",
  ];
  const fields = [
    ["Company", job.companyName],
    ["Department", job.department],
    ["Locations", job.locations.join("; ")],
    ["Work mode", workModes[job.workMode]],
    ["Salary", salary(job)],
    ["Employment type", job.employmentType === "unknown" ? "" : job.employmentType],
    ["First seen", when(job.firstSeenTime, "")],
    ["Age counted from", when(job.ageBasisTime, "")],
    ["State", state.filter(Boolean).join(", ")],
  ];
  return (
    <dl className="fields">
      {fields.map(([name, value]) => (
        <div key={name}>
          <dt>{name}</dt>
          <dd>{value || "Not given"}</dd>
        </div>
      ))}
    </dl>
  );
}
