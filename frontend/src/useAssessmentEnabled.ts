import { useQuery } from "@connectrpc/connect-query";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

// Whether the server has an LLM. Without one nothing offers an Assessment. It is
// false until the server answers.
export function useAssessmentEnabled() {
  return useQuery(SystemService.method.getStatus).data?.assessmentEnabled === true;
}
