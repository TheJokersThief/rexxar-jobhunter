import { useQuery } from "@connectrpc/connect-query";
import { Anchor, Group, Stack, Text, Title } from "@mantine/core";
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
  return (
    <>
      <QueryState what="the Job" query={query} />
      {job && query.data && <Detail job={job} detail={query.data} />}
    </>
  );
}

export function JobDetailPage() {
  const { id = "" } = useParams();
  // The query string is the state of the list that the Job was opened from.
  const { search } = useLocation();
  return (
    <>
      <Anchor component={Link} to={{ pathname: "/", search }} size="sm">
        Back to Jobs
      </Anchor>
      {/^\d{1,18}$/.test(id) ? <LoadedJob key={id} id={BigInt(id)} /> : <Text>No such Job</Text>}
    </>
  );
}
