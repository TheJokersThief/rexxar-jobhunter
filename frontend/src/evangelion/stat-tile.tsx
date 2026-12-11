// Copied from EVA-UI and made smaller. See NOTICE.
import type { ReactNode } from "react";

/** One readout: a large value with its unit. */
export function EvaStatTile({ value, unit }: { value: ReactNode; unit: ReactNode }) {
  return (
    <div className="eu-sync-ro eu-sync-part">
      <span className="eu-sync-ro-v">
        <b>{value}</b>
        <small>{unit}</small>
      </span>
    </div>
  );
}
