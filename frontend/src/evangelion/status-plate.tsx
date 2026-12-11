// Copied from EVA-UI and made smaller. See NOTICE.
import type { ReactNode } from "react";

export type EvaStatusTone = "neutral" | "ok" | "warn" | "alert";

/**
 * A state badge: an outlined plate whose colour follows its tone. The alert
 * tone fills it. It is a span, so that it can be inside a line of text.
 */
export function EvaStatusPlate({ tone, label }: { tone: EvaStatusTone; label: ReactNode }) {
  return (
    <span className="eu-sync-plate eu-sync-part" data-tone={tone}>
      {label}
    </span>
  );
}
