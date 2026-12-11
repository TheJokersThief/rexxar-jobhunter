import type { Duration } from "@bufbuild/protobuf/wkt";

export function milliseconds(d: Duration | undefined) {
  return d ? Number(d.seconds) * 1000 + d.nanos / 1e6 : 0;
}

export function shortDuration(ms: number) {
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)} s`;
  return `${ms >= 10 ? Math.round(ms) : ms.toFixed(2)} ms`;
}
