import { useQuery } from "@connectrpc/connect-query";
import { RuleSetService, type SavedRuleSet } from "./gen/rexxar/ruleset/v1/ruleset_pb";

// "rules" is the id of a saved Rule Set, "new", or absent for the default.
// Any other text is a mistake in the URL, so it counts as absent.
function parseChoice(named: string) {
  const choice = /^(new|\d{1,18})$/.test(named) ? named : null;
  const creating = choice === "new";
  const chosenId = choice && !creating ? BigInt(choice) : undefined;
  return { creating, chosenId };
}

function findSet(list: SavedRuleSet[], chosenId: bigint | undefined) {
  return list.find((set) => (chosenId === undefined ? set.isDefault : set.id === chosenId));
}

// The Rule Set that the URL names.
export function useRuleSetChoice(named: string) {
  const sets = useQuery(RuleSetService.method.listRuleSets);
  const list = sets.data?.ruleSets ?? [];
  const { creating, chosenId } = parseChoice(named);
  const selected = creating ? undefined : findSet(list, chosenId);
  const selectedId = creating ? undefined : (chosenId ?? selected?.id);
  const broken = selected?.loadError;
  // Without the named Rule Set the editor would show, and save, a new one.
  const editable = !sets.isPending && !broken && (chosenId === undefined || !!selected);
  const draftKey = selected ? String(selected.id) : "new";
  return { sets, list, creating, selected, selectedId, broken, editable, draftKey };
}

export type RuleSetChoice = ReturnType<typeof useRuleSetChoice>;
