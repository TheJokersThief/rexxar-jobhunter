import { useQuery } from "@connectrpc/connect-query";
import { Text, Title } from "@mantine/core";
import { DeadItems } from "./DeadItems";
import { unreachable } from "./errors";
import { when } from "./format";
import { PipelineService } from "./gen/rexxar/pipeline/v1/pipeline_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { QueryState } from "./QueryState";
import { RerunNormalizer } from "./RerunNormalizer";
import { useTitle } from "./useTitle";

// The workers run in the background, so the counts change on their own.
const REFRESH_MS = 5000;

export function PipelinePage() {
  useTitle("System");
  const query = useQuery(
    PipelineService.method.getPipelineStatus,
    {},
    { refetchInterval: REFRESH_MS },
  );
  const status = query.data;
  const version = useQuery(SystemService.method.getStatus).data;
  return (
    <>
      <Title order={2} mb="sm">
        System
      </Title>
      {version && (
        <Text size="sm" mb="sm">
          Rexxar {version.version}, database schema {version.schemaVersion}
        </Text>
      )}
      <QueryState what="the Pipeline status" query={query} />
      {status && (
        <ul className="line plain-list stats" aria-label="Pipeline status">
          <li>Queue depth: {String(status.queueDepth)}</li>
          <li>Dead Work Items: {String(status.deadItemCount)}</li>
          <li>Last Poll: {when(status.lastPollTime)}</li>
        </ul>
      )}
      {/* A server that is down needs only one error. */}
      {!(query.error && unreachable(query.error)) && <DeadItems />}
      <RerunNormalizer />
    </>
  );
}
