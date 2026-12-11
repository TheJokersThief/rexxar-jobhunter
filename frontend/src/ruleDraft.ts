// The editor form of a Rule, and its conversion to and from the proto message.
// The checks repeat the ones of the backend, so a half-typed Rule is not sent.
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
  CategoryDimension,
  RedFlagSeverity,
  type Rule,
  RuleKind,
  RuleSchema,
} from "./gen/rexxar/rules/v1/rules_pb";

export type RuleType =
  | "age"
  | "location"
  | "title"
  | "salary"
  | "category"
  | "redFlag"
  | "similarToStarred";

// Inputs hold text, so a value can be empty or wrong while the user types it.
export interface DraftRule {
  // Identifies the input row of the Rule. It is not part of the Rule.
  id: string;
  // Empty for a Rule without a name.
  name: string;
  kind: RuleKind;
  type: RuleType;
  includeUnknown: boolean;
  weight: string;
  maxDays: string;
  // The lists have one value on each line, because a value can hold a comma.
  countries: string;
  cities: string;
  texts: string;
  allowRemote: boolean;
  titles: string;
  notContains: boolean;
  minAmount: string;
  currency: string;
  dimension: CategoryDimension;
  values: string[];
  flagBy: "severity" | "id";
  severity: RedFlagSeverity;
  flagId: string;
  minSimilarity: string;
}

export const dimensions = [
  {
    id: CategoryDimension.WORK_MODE,
    label: "work mode",
    values: ["onsite", "hybrid", "remote"],
  },
  {
    id: CategoryDimension.MATURITY,
    label: "maturity",
    values: ["startup", "scale-up", "established", "old-school"],
  },
  {
    id: CategoryDimension.EMPLOYMENT_TYPE,
    label: "employment type",
    values: ["full_time", "part_time", "contract", "temporary", "intern"],
  },
];

export const severities = [
  { id: RedFlagSeverity.INFO, label: "info" },
  { id: RedFlagSeverity.WARN, label: "warn" },
  { id: RedFlagSeverity.HIGH, label: "high" },
];

let lastId = 0;

export function newRule(): DraftRule {
  lastId += 1;
  return {
    id: `new-${lastId}`,
    name: "",
    kind: RuleKind.WEIGHT,
    type: "title",
    includeUnknown: false,
    weight: "10",
    maxDays: "14",
    countries: "",
    cities: "",
    texts: "",
    allowRemote: false,
    titles: "",
    notContains: false,
    minAmount: "",
    currency: "",
    dimension: CategoryDimension.WORK_MODE,
    values: [],
    flagBy: "severity",
    severity: RedFlagSeverity.HIGH,
    flagId: "",
    minSimilarity: "0.85",
  };
}

export function toDraft(rule: Rule): DraftRule {
  const draft = newRule();
  draft.name = rule.name;
  draft.kind = rule.kind;
  draft.includeUnknown = rule.includeUnknown;
  if (rule.kind === RuleKind.WEIGHT) draft.weight = String(rule.weight);
  const { criterion } = rule;
  switch (criterion.case) {
    case "age":
      return { ...draft, type: "age", maxDays: String(criterion.value.maxDays) };
    case "location": {
      const { countries, cities, texts, allowRemote } = criterion.value;
      return {
        ...draft,
        type: "location",
        countries: countries.join("\n"),
        cities: cities.join("\n"),
        texts: texts.join("\n"),
        allowRemote,
      };
    }
    case "title":
      return {
        ...draft,
        type: "title",
        titles: criterion.value.values.join("\n"),
        notContains: criterion.value.notContains,
      };
    case "salary":
      return {
        ...draft,
        type: "salary",
        minAmount: criterion.value.minAmount?.toString() ?? "",
        currency: criterion.value.currency,
      };
    case "category":
      return {
        ...draft,
        type: "category",
        dimension: criterion.value.dimension,
        values: [...criterion.value.values],
      };
    case "similarToStarred":
      return {
        ...draft,
        type: "similarToStarred",
        minSimilarity: String(criterion.value.minSimilarity),
      };
    case "redFlag": {
      const { match } = criterion.value;
      if (match.case === "flagId") {
        return { ...draft, type: "redFlag", flagBy: "id", flagId: match.value };
      }
      return { ...draft, type: "redFlag", severity: match.value ?? draft.severity };
    }
    default:
      return draft;
  }
}

type Criterion = NonNullable<MessageInitShape<typeof RuleSchema>["criterion"]>;

const lines = (text: string) =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

export const bytes = (text: string) => new TextEncoder().encode(text).length;

function checkList(values: string[]) {
  if (values.length > 100) return "Use at most 100 values.";
  if (values.some((value) => bytes(value) > 200)) return "A value is too long.";
}

// The result is the criterion, or why there is none yet.
const criteria: Record<RuleType, (draft: DraftRule) => Criterion | string> = {
  age: ({ maxDays }) => {
    const days = Number(maxDays);
    if (!/^\d+$/.test(maxDays) || days < 1 || days > 36500) {
      return "Enter the maximum age in days, from 1 to 36500.";
    }
    return { case: "age", value: { maxDays: days } };
  },
  location: (draft) => {
    const countries = lines(draft.countries);
    const cities = lines(draft.cities);
    const texts = lines(draft.texts);
    const { allowRemote } = draft;
    if (!allowRemote && countries.length + cities.length + texts.length === 0) {
      return "Enter a place, or allow remote.";
    }
    return (
      checkList(countries) ??
      checkList(cities) ??
      checkList(texts) ?? { case: "location", value: { countries, cities, texts, allowRemote } }
    );
  },
  title: ({ titles, notContains }) => {
    const values = lines(titles);
    if (values.length === 0) return "Enter a title word.";
    return checkList(values) ?? { case: "title", value: { values, notContains } };
  },
  salary: (draft) => {
    const amount = draft.minAmount.trim();
    if (!amount) return { case: "salary", value: {} };
    // 18 digits always fit the int64 of the message.
    if (!/^\d{1,18}$/.test(amount) || BigInt(amount) < 1n) {
      return "Enter the minimum salary as a positive whole number, or leave it empty.";
    }
    const currency = draft.currency.trim().toUpperCase();
    if (!/^[A-Z]{3}$/.test(currency)) return "Enter a three letter currency code, such as EUR.";
    return { case: "salary", value: { minAmount: BigInt(amount), currency } };
  },
  category: ({ dimension, values }) => {
    if (values.length === 0) return "Select a value.";
    return { case: "category", value: { dimension, values } };
  },
  similarToStarred: ({ minSimilarity }) => {
    const least = Number(minSimilarity);
    // Written so that a text which is no number fails.
    if (!(least > 0 && least <= 1)) {
      return "Enter the minimum similarity: more than 0 and at most 1.";
    }
    return { case: "similarToStarred", value: { minSimilarity: least } };
  },
  redFlag: ({ flagBy, severity, flagId }) => {
    if (flagBy === "severity") {
      return { case: "redFlag", value: { match: { case: "minSeverity", value: severity } } };
    }
    const id = flagId.trim();
    if (!id) return "Enter a flag id.";
    return checkList([id]) ?? { case: "redFlag", value: { match: { case: "flagId", value: id } } };
  },
};

export function toRule(draft: DraftRule): Rule | string {
  let weight = 0;
  if (draft.kind === RuleKind.WEIGHT) {
    weight = Number(draft.weight);
    if (!/^-?\d+$/.test(draft.weight) || weight === 0 || Math.abs(weight) > 2147483647) {
      return "Enter a weight: a whole number that is not 0.";
    }
  }
  const name = draft.name.trim();
  if (bytes(name) > 100) return "The Rule name is too long.";
  const criterion = criteria[draft.type](draft);
  if (typeof criterion === "string") return criterion;
  const { kind, includeUnknown } = draft;
  return create(RuleSchema, { name, kind, includeUnknown, weight, criterion });
}

// What the app calls a Rule: its name, else what it matches.
export const ruleName = (rule: Rule) => rule.name || describe(rule);

const typeNames: Record<RuleType, string> = {
  age: "age",
  location: "location",
  title: "title",
  salary: "salary",
  category: "category",
  redFlag: "red flag",
  similarToStarred: "similarity",
};

// What a Rule in the editor matches. A Rule that is not complete has only a type.
export function describeDraft(draft: DraftRule): string {
  // The weight and the name do not change what a Rule matches.
  const rule = toRule({ ...draft, name: "", weight: "1" });
  return typeof rule === "string" ? `incomplete ${typeNames[draft.type]} Rule` : describe(rule);
}

// A short text of the criterion.
export function describe({ criterion }: Rule): string {
  switch (criterion.case) {
    case "age":
      return `newer than ${criterion.value.maxDays}d`;
    case "location": {
      const { countries, cities, texts, allowRemote } = criterion.value;
      const places = [...countries, ...cities, ...texts, ...(allowRemote ? ["remote"] : [])];
      return `location: ${places.join(", ")}`;
    }
    case "title": {
      const verb = criterion.value.notContains ? "lacks" : "has";
      return `title ${verb} "${criterion.value.values.join('" or "')}"`;
    }
    case "salary": {
      const { minAmount, currency } = criterion.value;
      return minAmount === undefined ? "salary listed" : `salary ≥ ${minAmount} ${currency}`;
    }
    case "category": {
      const dimension = dimensions.find((d) => d.id === criterion.value.dimension);
      return `${dimension?.label}: ${criterion.value.values.join(", ")}`;
    }
    case "similarToStarred":
      return `similar to shortlisted ≥ ${criterion.value.minSimilarity}`;
    case "redFlag": {
      const { match } = criterion.value;
      if (match.case === "flagId") return `red flag ${match.value}`;
      return `red flag ≥ ${severities.find((s) => s.id === match.value)?.label}`;
    }
    default:
      return "rule";
  }
}
