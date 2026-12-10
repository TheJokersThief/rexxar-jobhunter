import { useQuery } from "@connectrpc/connect-query";
import { Title } from "@mantine/core";
import { DeadItems } from "./DeadItems";
import { when } from "./format";
import { PipelineService } from "./gen/rexxar/pipeline/v1/pipeline_pb";
import { QueryState } from "./QueryState";
import { RerunNormalizer } from "./RerunNormalizer";

// The workers run in the background, so the counts change on their own.
const REFRESH_MS = 5000;

export function PipelinePage() {
  const query = useQuery(
    PipelineService.method.getPipelineStatus,
    {},
    { refetchInterval: REFRESH_MS },
  );
  const status = query.data;
  return (
    <>
      <Title order={2} mb="sm">
        Pipeline
      </Title>
      <QueryState what="the Pipeline status" query={query} />
      {status && (
        <ul className="line plain-list stats" aria-label="Pipeline status">
          <li>Queue depth: {String(status.queueDepth)}</li>
          <li>Dead Work Items: {String(status.deadItemCount)}</li>
          <li>Last Poll: {when(status.lastPollTime)}</li>
        </ul>
      )}
      <DeadItems />
      <RerunNormalizer />
    </>
  );
}
