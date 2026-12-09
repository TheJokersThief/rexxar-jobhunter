import { useMutation } from "@connectrpc/connect-query";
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
        <span className="rule-error">
          {" "}
          Failed {status.consecutiveFailures} times: {status.lastError}
        </span>
      )}
    </>
  );
}

function Enabled({ company }: { company: Company }) {
  const save = useMutation(CompanyService.method.setCompanyEnabled, { onSuccess: useRefresh() });
  return (
    <>
      <input
        type="checkbox"
        aria-label={`Enabled: ${company.name}`}
        checked={company.enabled}
        disabled={save.isPending}
        onChange={(e) => save.mutate({ id: company.id, enabled: e.target.checked })}
      />
      <MutationError error={save.error} />
    </>
  );
}

export function CompanyRow({ company }: { company: Company }) {
  return (
    <tr>
      <th scope="row">{company.name}</th>
      <td>
        {atsKinds[company.atsKind]}: {company.slug}
      </td>
      <td>
        <Enabled company={company} />
      </td>
      <td>
        <MaturityOverride
          companyId={company.id}
          label={`Maturity of ${company.name}`}
          value={company.maturity}
        />
      </td>
      <td>
        <Poll status={company.pollStatus} />
      </td>
    </tr>
  );
}
