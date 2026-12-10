import { useMutation } from "@connectrpc/connect-query";
import { Checkbox, Table, Text } from "@mantine/core";
import { atsKinds } from "./atsKinds";
import { when } from "./format";
import { type Company, CompanyService, type PollStatus } from "./gen/rexxar/company/v1/company_pb";
import { MaturityOverride } from "./MaturityOverride";
import { MutationError } from "./MutationError";
import { useRefresh } from "./useRefresh";

function Poll({ status }: { status: PollStatus | undefined }) {
  if (!status) return "Not polled yet";
  return (
    <>
      Last Poll {when(status.lastPollTime)}. Last success {when(status.lastSuccessTime)}
      {status.lastSuccessTime && `, ${status.lastJobCount} postings`}.
      {status.lastError && (
        <Text span inherit c="red">
          {" "}
          Failed {status.consecutiveFailures} times: {status.lastError}
        </Text>
      )}
    </>
  );
}

function Enabled({ company }: { company: Company }) {
  const save = useMutation(CompanyService.method.setCompanyEnabled, { onSuccess: useRefresh() });
  return (
    <>
      <Checkbox
        aria-label={`Enabled: ${company.name}`}
        checked={company.enabled}
        disabled={save.isPending}
        onChange={(e) => save.mutate({ id: company.id, enabled: e.currentTarget.checked })}
      />
      <MutationError error={save.error} />
    </>
  );
}

export function CompanyRow({ company }: { company: Company }) {
  return (
    <Table.Tr>
      <Table.Th scope="row">{company.name}</Table.Th>
      <Table.Td>
        {atsKinds[company.atsKind]}: {company.slug}
      </Table.Td>
      <Table.Td>
        <Enabled company={company} />
      </Table.Td>
      <Table.Td>
        <MaturityOverride
          companyId={company.id}
          label={`Maturity of ${company.name}`}
          value={company.maturity}
        />
      </Table.Td>
      <Table.Td fz="xs">
        <Poll status={company.pollStatus} />
      </Table.Td>
    </Table.Tr>
  );
}
