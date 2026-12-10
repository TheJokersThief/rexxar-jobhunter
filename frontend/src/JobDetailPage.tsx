import { useQuery } from "@connectrpc/connect-query";
import { Anchor, Group, Stack, Text, Title } from "@mantine/core";
import { useEffect } from "react";
import { Link, useLocation, useParams } from "react-router";
import { type GetJobResponse, type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { JobAssessment } from "./JobAssessment";
import { JobCategories } from "./JobCategories";
import { JobFields } from "./JobFields";
import { JobFlags } from "./JobFlags";
import { PostingLink } from "./PostingLink";
import { QueryState } from "./QueryState";
import { SimilarJobs } from "./SimilarJobs";
import { SnapshotTimeline } from "./SnapshotTimeline";
import { StarButton } from "./StarButton";
import { useAssessmentEnabled } from "./useAssessmentEnabled";
import { useEmbeddings } from "./useEmbeddings";
import { useTitle } from "./useTitle";

function Detail({ job, detail }: { job: Job; detail: GetJobResponse }) {
  const title = job.title || "Untitled posting";
  const embeddings = useEmbeddings();
  const assessment = useAssessmentEnabled();
  return (
    <Stack component="article" gap="lg" mt="sm" className="detail">
      <Group gap="sm">
        <Title order={2} size="h2" fz="xl">
          {title}
        </Title>
        <PostingLink url={job.url} title={title} />
        <StarButton job={job} />
      </Group>
      <JobFields job={job} />
      <JobCategories job={job} categories={detail.categories} />
      <JobFlags jobId={job.id} flags={detail.redFlags} />
      {assessment && <JobAssessment jobId={job.id} />}
      <SnapshotTimeline snapshots={detail.snapshots} />
      <section aria-label="Description">
        <Title order={3} mb="xs">
          Description
        </Title>
        <Text size="sm" className="description">
          {detail.description || "No description"}
        </Text>
      </section>
      {embeddings && <SimilarJobs id={job.id} />}
    </Stack>
  );
}

function LoadedJob({ id }: { id: bigint }) {
  const query = useQuery(JobService.method.getJob, { id });
  const job = query.data?.job;
  useTitle(job ? job.title || "Untitled posting" : "Job");
  // The list can be scrolled far down, and a Job starts at its top.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, []);
  return (
    <>
      <QueryState what="the Job" query={query} missing="This job no longer exists." />
      {job && query.data && <Detail job={job} detail={query.data} />}
    </>
  );
}

// The lists other than All Jobs that a Job opens from.
const backTo: Record<string, string> = { "/": "Back to Inbox", "/shortlist": "Back to Shortlist" };

export function JobDetailPage() {
  const { id = "" } = useParams();
  // The query string is the state of the list that the Job was opened from.
  const { search, state } = useLocation();
  const from: string = state?.from ?? "/jobs";
  return (
    <>
      <Anchor component={Link} to={{ pathname: from, search }} state={{ back: true }} size="sm">
        {backTo[from] ?? "Back to Jobs"}
      </Anchor>
      {/^\d{1,18}$/.test(id) ? <LoadedJob key={id} id={BigInt(id)} /> : <Text>No such Job</Text>}
    </>
  );
}
