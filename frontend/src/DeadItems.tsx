import { useInfiniteQuery, useMutation } from "@connectrpc/connect-query";
import { Button, Text, Title } from "@mantine/core";
import { when } from "./format";
import { PipelineService, type WorkItem } from "./gen/rexxar/pipeline/v1/pipeline_pb";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";

// Workers add dead Work Items in the background.
const REFRESH_MS = 5000;

function DeadItem({ item }: { item: WorkItem }) {
  const retry = useMutation(PipelineService.method.retryWorkItem, { onSuccess: useRefresh() });
  return (
    <li>
      <strong>{item.kind}</strong> {item.payload} (queued {when(item.createdTime)}, {item.attempts}{" "}
      attempts){" "}
      <Button
        size="compact-xs"
        disabled={retry.isPending}
        aria-label={`Retry ${item.kind} Work Item ${item.id}`}
        onClick={() => retry.mutate({ id: item.id })}
      >
        Retry
      </Button>
      <Text size="xs" c="red">
        {item.lastError}
      </Text>
      <MutationError error={retry.error} />
    </li>
  );
}

export function DeadItems() {
  const query = useInfiniteQuery(
    PipelineService.method.listDeadWorkItems,
    { pageToken: "" },
    {
      pageParamKey: "pageToken",
      refetchInterval: REFRESH_MS,
      getNextPageParam: (page) => page.nextPageToken || undefined,
    },
  );
  const items = query.data?.pages.flatMap((page) => page.workItems);
  return (
    <section aria-label="Dead Work Items">
      <Title order={3} mb="xs">
        Dead Work Items
      </Title>
      <QueryState what="dead Work Items" query={query} />
      {items?.length === 0 && <Text size="sm">No dead Work Items</Text>}
      <ul className="list">
        {items?.map((item) => (
          <DeadItem key={String(item.id)} item={item} />
        ))}
      </ul>
      {query.hasNextPage && (
        <Button disabled={query.isFetchingNextPage} onClick={() => query.fetchNextPage()}>
          Show more
        </Button>
      )}
    </section>
  );
}
