import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Anchor, Badge, Group, Text } from "@mantine/core";
import type { RefObject } from "react";
import { Link } from "react-router";
import { milliseconds, shortDuration } from "./duration";
import type { ListTracesResponse } from "./gen/rexxar/telemetry/v1/telemetry_pb";
import { Pages } from "./JobResults";
import type { JobsUrl } from "./jobsUrl";
import { QueryState } from "./QueryState";

type Props = {
  query: { data: ListTracesResponse | undefined; error: Error | null; refetch: () => unknown };
  url: JobsUrl;
  list: RefObject<HTMLElement | null>;
};

export function TraceList({ query, url, list }: Props) {
  const traces = query.data?.traces;
  const link = (id: string) => {
    const next = new URLSearchParams(url.params);
    next.set("trace", id);
    return { search: next.toString() };
  };
  return (
    <>
      <QueryState what="traces" query={query} />
      {traces?.length === 0 && <Text size="sm">No traces match.</Text>}
      <ul className="plain-list traces">
        {traces?.map((trace) => (
          <li key={trace.traceId}>
            <Text size="xs" c="dimmed" className="trace-time">
              {trace.startTime && timestampDate(trace.startTime).toLocaleString()}
            </Text>
            <Anchor component={Link} to={link(trace.traceId)} size="sm" className="trace-name">
              {trace.operation}
            </Anchor>
            <Group gap="xs" wrap="nowrap" justify="flex-end">
              {trace.error && (
                <Badge color="red" variant="outline" size="sm">
                  Error
                </Badge>
              )}
              {trace.slow && (
                <Badge color="orange" variant="outline" size="sm">
                  Slow
                </Badge>
              )}
              <Text size="sm">{shortDuration(milliseconds(trace.duration))}</Text>
            </Group>
          </li>
        ))}
      </ul>
      <Pages url={url} next={query.data?.nextPageToken || undefined} list={list} />
    </>
  );
}
