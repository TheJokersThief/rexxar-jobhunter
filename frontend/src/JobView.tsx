// One Job in the order of a decision: what it is, the verdict, the text, and
// then what the user needs less often.
import { Badge, Group, Stack, Text, Title } from "@mantine/core";
import { type ReactNode, type Ref, useEffect, useState } from "react";
import { Description } from "./Description";
import { age, salary, workModes } from "./format";
import type { GetJobResponse, Job } from "./gen/rexxar/job/v1/job_pb";
import { JobAssessment } from "./JobAssessment";
import { JobCategories } from "./JobCategories";
import { JobFlags } from "./JobFlags";
import { recordLooked } from "./lookedAt";
import { CompanyInitial } from "./marks";
import { SimilarJobs } from "./SimilarJobs";
import { SnapshotTimeline } from "./SnapshotTimeline";
import { useAssessmentEnabled } from "./useAssessmentEnabled";
import { useEmbeddings } from "./useEmbeddings";
import { WhyScore } from "./WhyScore";

function Facts({ job }: { job: Job }) {
  const facts = [
    job.locations.join("; "),
    workModes[job.workMode],
    job.department,
    salary(job) || "Salary not listed",
    job.ageBasisTime && age(job.ageBasisTime),
  ].filter(Boolean);
  const states = [
    job.closed && "Closed",
    job.ignored && "Not for me",
    job.companyDisabled && "Company disabled",
  ].filter(Boolean);
  return (
    <div>
      <Text fw={600}>
        <CompanyInitial name={job.companyName} />
        {job.companyName}
      </Text>
      <Text size="sm" c="dimmed">
        {facts.join(" · ")}
      </Text>
      {states.length > 0 && (
        <Group gap="xs">
          {states.map((state) => (
            <Badge key={String(state)} size="sm" color="gray">
              {state}
            </Badge>
          ))}
        </Group>
      )}
    </div>
  );
}

// Compares every Job, so it waits until the user opens it.
function Similar({ id }: { id: bigint }) {
  const [opened, setOpened] = useState(false);
  return (
    <details onToggle={(event) => event.currentTarget.open && setOpened(true)}>
      <summary>Similar Jobs</summary>
      {opened && <SimilarJobs id={id} />}
    </details>
  );
}

type Props = {
  job: Job;
  detail: GetJobResponse;
  actions: ReactNode;
  // The list is scored with unsaved Rules, which cannot explain a Score here.
  unsaved?: boolean;
  headingRef?: Ref<HTMLHeadingElement>;
};

export function JobView({ job, detail, actions, unsaved, headingRef }: Props) {
  const embeddings = useEmbeddings();
  const assessment = useAssessmentEnabled();
  useEffect(() => recordLooked([job.id]), [job.id]);
  return (
    <Stack component="article" gap="lg" className="detail">
      <Stack gap="xs">
        <Title order={2} size="h2" fz="xl" ref={headingRef} tabIndex={-1}>
          {job.title || "Untitled posting"}
        </Title>
        <Facts job={job} />
        {actions}
      </Stack>
      {assessment && <JobAssessment jobId={job.id} />}
      {unsaved ? (
        <Text size="sm" c="dimmed">
          Save the Rules to see why this Job has its Score.
        </Text>
      ) : (
        <WhyScore job={job} rules={detail.rules} />
      )}
      <JobFlags jobId={job.id} flags={detail.redFlags} />
      <section aria-label="Description">
        <Title order={3} mb="xs">
          Description
        </Title>
        <Description
          key={String(job.id)}
          text={detail.description}
          introLines={detail.introLines}
          company={job.companyName}
        />
      </section>
      <div>
        {embeddings && <Similar id={job.id} />}
        <details>
          <summary>History</summary>
          <SnapshotTimeline snapshots={detail.snapshots} />
        </details>
        <details>
          <summary>Correct this job</summary>
          <JobCategories job={job} categories={detail.categories} />
        </details>
      </div>
    </Stack>
  );
}
