import { useMutation } from "@connectrpc/connect-query";
import { Table, Title } from "@mantine/core";
import { type Category, type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { CategoryDimension } from "./gen/rexxar/rules/v1/rules_pb";
import { MaturityOverride } from "./MaturityOverride";
import { MutationError } from "./MutationError";
import { OverrideSelect } from "./OverrideSelect";
import { useRefresh } from "./useRefresh";

const names: Record<number, string> = {
  [CategoryDimension.WORK_MODE]: "Work mode",
  [CategoryDimension.MATURITY]: "Maturity",
  [CategoryDimension.EMPLOYMENT_TYPE]: "Employment type",
};

const overridden = (category: Category) => (category.source === "override" ? category.value : "");

function WorkModeOverride({ jobId, value }: { jobId: bigint; value: string }) {
  const save = useMutation(JobService.method.setJobWorkMode, { onSuccess: useRefresh() });
  return (
    <>
      <OverrideSelect
        label="Override work mode"
        value={value}
        options={["onsite", "hybrid", "remote"]}
        disabled={save.isPending}
        onChange={(workMode) => save.mutate({ id: jobId, workMode })}
      />
      <MutationError error={save.error} />
    </>
  );
}

// The employment type has no Override.
function Control({ job, category }: { job: Job; category: Category }) {
  if (category.dimension === CategoryDimension.WORK_MODE) {
    return <WorkModeOverride jobId={job.id} value={overridden(category)} />;
  }
  if (category.dimension !== CategoryDimension.MATURITY) return null;
  return (
    <MaturityOverride
      companyId={job.companyId}
      label={`Override maturity of ${job.companyName} (all its Jobs)`}
      value={overridden(category)}
    />
  );
}

export function JobCategories({ job, categories }: { job: Job; categories: Category[] }) {
  return (
    <section aria-label="Categories">
      <Title order={3} mb="xs">
        Categories
      </Title>
      <Table.ScrollContainer type="native" minWidth={360}>
        <Table w="auto" horizontalSpacing="xs">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Category</Table.Th>
              <Table.Th>Value</Table.Th>
              <Table.Th>Source</Table.Th>
              <Table.Th>Override</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {categories.map((category) => (
              <Table.Tr key={category.dimension}>
                <Table.Th scope="row">{names[category.dimension]}</Table.Th>
                <Table.Td>{category.value}</Table.Td>
                <Table.Td>{category.source || "none"}</Table.Td>
                <Table.Td>
                  <Control job={job} category={category} />
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </section>
  );
}
