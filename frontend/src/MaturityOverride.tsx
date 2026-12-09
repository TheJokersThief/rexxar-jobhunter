import { useMutation } from "@connectrpc/connect-query";
import { CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { MutationError } from "./MutationError";
import { OverrideSelect } from "./OverrideSelect";
import { useRefresh } from "./useRefresh";

const maturities = ["startup", "scale-up", "established", "old-school"];

type Props = { companyId: bigint; label: string; value: string };

export function MaturityOverride({ companyId, label, value }: Props) {
  const save = useMutation(CompanyService.method.setCompanyMaturity, { onSuccess: useRefresh() });
  return (
    <>
      <OverrideSelect
        label={label}
        value={value}
        options={maturities}
        disabled={save.isPending}
        onChange={(maturity) => save.mutate({ id: companyId, maturity })}
      />
      <MutationError error={save.error} />
    </>
  );
}
