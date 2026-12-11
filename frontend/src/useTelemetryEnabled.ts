import { useQuery } from "@connectrpc/connect-query";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

// Whether the server keeps telemetry. It is false until the server answers.
export function useTelemetryEnabled() {
  return useQuery(SystemService.method.getStatus).data?.telemetryEnabled === true;
}
