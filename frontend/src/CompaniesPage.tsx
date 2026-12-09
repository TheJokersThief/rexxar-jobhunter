import { useQuery } from "@connectrpc/connect-query";
import { AddCompanyForm } from "./AddCompanyForm";
import { CompanyRow } from "./CompanyRow";
import { type Company, CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { QueryState } from "./QueryState";

// Polls run in the background, so their status changes without an action here.
const REFRESH_MS = 5000;

function Companies({ companies }: { companies: Company[] }) {
  if (companies.length === 0) return <p>No Companies yet</p>;
  return (
    <table>
      <thead>
        <tr>
          <th>Company</th>
          <th>Job board</th>
          <th>Enabled</th>
          <th>Maturity</th>
          <th>Poll status</th>
        </tr>
      </thead>
      <tbody>
        {companies.map((company) => (
          <CompanyRow key={String(company.id)} company={company} />
        ))}
      </tbody>
    </table>
  );
}

export function CompaniesPage() {
  const query = useQuery(CompanyService.method.listCompanies, {}, { refetchInterval: REFRESH_MS });
  return (
    <>
      <h2>Companies</h2>
      <AddCompanyForm />
      <QueryState what="Companies" query={query} />
      {query.data && <Companies companies={query.data.companies} />}
    </>
  );
}
