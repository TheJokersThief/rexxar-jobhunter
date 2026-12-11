import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Button, Group, Table, Text, Title } from "@mantine/core";
import { AddCompanyForm } from "./AddCompanyForm";
import { CompanyRow } from "./CompanyRow";
import { type Company, CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { MutationError } from "./MutationError";
import { QueryState } from "./QueryState";
import { useRefresh } from "./useRefresh";
import { useTitle } from "./useTitle";

// Polls run in the background, so their status changes without an action here.
const REFRESH_MS = 5000;

function Companies({ companies }: { companies: Company[] }) {
  if (companies.length === 0) return <Text>No Companies yet</Text>;
  return (
    <Table.ScrollContainer type="native" minWidth={760}>
      <Table highlightOnHover>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Company</Table.Th>
            <Table.Th>Job board</Table.Th>
            <Table.Th>Enabled</Table.Th>
            <Table.Th>Maturity</Table.Th>
            <Table.Th>Poll status</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {companies.map((company) => (
            <CompanyRow key={String(company.id)} company={company} />
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

function queuedText(queued: number) {
  const text = `Queued ${queued} ${queued === 1 ? "Poll" : "Polls"}`;
  return queued === 0 ? `${text}: all are already due or running` : text;
}

function PollAll() {
  const poll = useMutation(CompanyService.method.pollAllCompanies, { onSuccess: useRefresh() });
  return (
    <Group gap="xs">
      <Button variant="default" size="xs" loading={poll.isPending} onClick={() => poll.mutate({})}>
        Poll all now
      </Button>
      {poll.data && (
        <Text role="status" size="xs">
          {queuedText(poll.data.queued)}
        </Text>
      )}
      <MutationError error={poll.error} />
    </Group>
  );
}

export function CompaniesPage() {
  useTitle("Companies");
  const query = useQuery(CompanyService.method.listCompanies, {}, { refetchInterval: REFRESH_MS });
  return (
    <>
      <Group justify="space-between" mb="sm">
        <Title order={2}>Companies</Title>
        <PollAll />
      </Group>
      <AddCompanyForm />
      <QueryState what="Companies" query={query} />
      {query.data && <Companies companies={query.data.companies} />}
    </>
  );
}
