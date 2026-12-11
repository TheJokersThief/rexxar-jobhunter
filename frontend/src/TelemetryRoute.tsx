import { useQuery } from "@connectrpc/connect-query";
import { Text } from "@mantine/core";
import { lazy, Suspense } from "react";
import { Navigate } from "react-router";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { QueryState } from "./QueryState";

// The view and its chart library load only when the view opens.
const TelemetryPage = lazy(() => import("./TelemetryPage"));

// The screen of a server without telemetry does not exist.
export function TelemetryRoute() {
  const status = useQuery(SystemService.method.getStatus);
  if (!status.data) return <QueryState what="the status" query={status} />;
  if (!status.data.telemetryEnabled) return <Navigate to="/" replace />;
  return (
    <Suspense fallback={<Text c="dimmed">Loading the view…</Text>}>
      <TelemetryPage />
    </Suspense>
  );
}
