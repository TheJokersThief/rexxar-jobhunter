import { useQuery } from "@connectrpc/connect-query";
import { useLocation } from "react-router";
import { JobService } from "./gen/rexxar/job/v1/job_pb";

// One Job, scored with the Rule Set that the URL names, else the default one.
export function useJobDetail(id: bigint) {
  const rules = new URLSearchParams(useLocation().search).get("rules") ?? "";
  return useQuery(JobService.method.getJob, {
    id,
    ruleSetId: /^\d{1,18}$/.test(rules) ? BigInt(rules) : 0n,
  });
}
