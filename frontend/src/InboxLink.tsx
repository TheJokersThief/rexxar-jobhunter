import { useQuery } from "@connectrpc/connect-query";
import { Badge, VisuallyHidden } from "@mantine/core";
import { NavLink, useLocation } from "react-router";
import { JobService } from "./gen/rexxar/job/v1/job_pb";

// The way to the Inbox, with the number of New Jobs of the chosen Rule Set.
export function InboxLink() {
  const rules = new URLSearchParams(useLocation().search).get("rules") ?? "";
  const chosen = /^\d{1,18}$/.test(rules);
  const count = useQuery(JobService.method.listJobs, {
    newOnly: true,
    pageSize: 1,
    ruleSet: chosen ? { case: "ruleSetId", value: BigInt(rules) } : { case: undefined },
  }).data?.newCount;
  return (
    <NavLink to={{ pathname: "/", search: chosen ? `?rules=${rules}` : "" }} end>
      Inbox
      {count !== undefined && (
        <Badge size="xs" ml={4} className="nav-count">
          {count}
          <VisuallyHidden> new</VisuallyHidden>
        </Badge>
      )}
    </NavLink>
  );
}
