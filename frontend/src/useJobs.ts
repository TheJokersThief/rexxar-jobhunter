import { fromJsonString, toJsonString } from "@bufbuild/protobuf";
import { callUnaryMethod, createConnectQueryKey, useTransport } from "@connectrpc/connect-query";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { JobService, type JobSort } from "./gen/rexxar/job/v1/job_pb";
import { type Rule, RuleSetSchema } from "./gen/rexxar/rules/v1/rules_pb";

export const rulesJson = (rules: Rule[]) =>
  toJsonString(RuleSetSchema, {
    $typeName: "rexxar.rules.v1.RuleSet",
    name: "",
    schemaVersion: 0,
    rules,
  });

export const rulesFromJson = (json: string) => fromJsonString(RuleSetSchema, json).rules;

type Request = {
  pageToken: string;
  showClosed: boolean;
  showIgnored: boolean;
  showDisabledCompanies: boolean;
  sort: JobSort;
  newOnly?: boolean;
  starredOnly?: boolean;
  appliedOnly?: boolean;
  // An unsaved definition wins over a saved id. Neither means the default.
  definition: Rule[] | undefined;
  ruleSetId: bigint | undefined;
  // The Rules that the request scores with.
  rules: Rule[];
  enabled: boolean;
};

// The result carries the Rules of its own request, because the matches of a Job
// follow their order and the previous result stays visible while the next loads.
export function useJobs({ definition, ruleSetId, rules, enabled, ...list }: Request) {
  const transport = useTransport();
  const input = {
    ...list,
    ruleSet: definition
      ? { case: "definition" as const, value: { rules: definition } }
      : ruleSetId !== undefined
        ? { case: "ruleSetId" as const, value: ruleSetId }
        : { case: undefined },
  };
  const key = createConnectQueryKey({
    schema: JobService.method.listJobs,
    input,
    transport,
    cardinality: "finite",
  });
  return useQuery({
    queryKey: [...key, rulesJson(rules)],
    queryFn: async ({ signal }) => ({
      response: await callUnaryMethod(transport, JobService.method.listJobs, input, { signal }),
      rules,
      isDefinition: definition !== undefined,
    }),
    placeholderData: keepPreviousData,
    enabled,
  });
}
