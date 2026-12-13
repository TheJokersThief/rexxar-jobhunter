import { AtsKind } from "./gen/rexxar/company/v1/company_pb";

export const atsKinds: Record<AtsKind, string> = {
  [AtsKind.UNSPECIFIED]: "Unknown",
  [AtsKind.GREENHOUSE]: "Greenhouse",
  [AtsKind.LEVER]: "Lever",
  [AtsKind.ASHBY]: "Ashby",
  [AtsKind.PERSONIO]: "Personio",
  [AtsKind.WORKABLE]: "Workable",
  [AtsKind.SMARTRECRUITERS]: "SmartRecruiters",
  [AtsKind.TEAMTAILOR]: "Teamtailor",
  [AtsKind.CAREERS]: "Careers site",
};
