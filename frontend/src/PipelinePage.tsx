import { useQuery } from "@connectrpc/connect-query";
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
      <h2>Pipeline</h2>
      <QueryState what="the Pipeline status" query={query} />
      {status && (
        <ul aria-label="Pipeline status">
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
