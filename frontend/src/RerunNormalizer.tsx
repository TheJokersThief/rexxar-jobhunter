import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Button, Group, NativeSelect, Stack, Text, Title } from "@mantine/core";
import { useState } from "react";
import { CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { PipelineService } from "./gen/rexxar/pipeline/v1/pipeline_pb";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";

export function RerunNormalizer() {
  // "0" is all Companies.
  const [company, setCompany] = useState("0");
  const companies = useQuery(CompanyService.method.listCompanies);
  const rerun = useMutation(PipelineService.method.rerunNormalizer, { onSuccess: useRefresh() });
  return (
    <Stack component="section" aria-label="Normalizer" gap="xs" align="start" mt="lg">
      <Title order={3}>Normalizer</Title>
      <Text size="sm">Queues each Job that an older version of the rules normalized.</Text>
      {companies.error && <QueryState what="Companies" query={companies} />}
      <Group gap="sm" align="end">
        <NativeSelect
          label="Company"
          value={company}
          onChange={(e) => setCompany(e.currentTarget.value)}
        >
          <option value="0">All Companies</option>
          {companies.data?.companies.map((c) => (
            <option key={String(c.id)} value={String(c.id)}>
              {c.name}
            </option>
          ))}
        </NativeSelect>
        <Button
          disabled={rerun.isPending}
          onClick={() => rerun.mutate({ companyId: BigInt(company) })}
        >
          Re-run Normalizer
        </Button>
      </Group>
      <MutationError error={rerun.error} />
      {rerun.data && (
        <Text role="status" size="sm">
          Queued {rerun.data.queued} Jobs
        </Text>
      )}
    </Stack>
  );
}
