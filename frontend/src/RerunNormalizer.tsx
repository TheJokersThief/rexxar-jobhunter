import { useMutation, useQuery } from "@connectrpc/connect-query";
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
    <section aria-label="Normalizer">
      <h3>Normalizer</h3>
      <p>Queues each Job that an older version of the rules normalized.</p>
      {companies.error && <QueryState what="Companies" query={companies} />}
      <label>
        Company{" "}
        <select value={company} onChange={(e) => setCompany(e.target.value)}>
          <option value="0">All Companies</option>
          {companies.data?.companies.map((c) => (
            <option key={String(c.id)} value={String(c.id)}>
              {c.name}
            </option>
          ))}
        </select>
      </label>{" "}
      <button
        type="button"
        disabled={rerun.isPending}
        onClick={() => rerun.mutate({ companyId: BigInt(company) })}
      >
        Re-run Normalizer
      </button>
      <MutationError error={rerun.error} />
      {rerun.data && <p role="status">Queued {rerun.data.queued} Jobs</p>}
    </section>
  );
}
