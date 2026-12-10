import { useId } from "react";
import {
  type CategoryDimension,
  type RedFlagSeverity,
  RuleKind,
} from "./gen/rexxar/rules/v1/rules_pb";
import { type DraftRule, dimensions, type RuleType, severities } from "./ruleDraft";
import { useEmbeddings } from "./useEmbeddings";

const unknownHelp: Partial<Record<RuleKind, string>> = {
  [RuleKind.REQUIRE]: "Also keeps Jobs with unknown values.",
  [RuleKind.EXCLUDE]: "Also drops Jobs with unknown values.",
  [RuleKind.WEIGHT]: "Also adds the weight to Jobs with unknown values.",
};

type Props = {
  number: number;
  rule: DraftRule;
  error: string | undefined;
  onChange: (rule: DraftRule) => void;
  onRemove: () => void;
};

export function RuleFields({ number, rule, error, onChange, onRemove }: Props) {
  const id = useId();
  const set = (fields: Partial<DraftRule>) => onChange({ ...rule, ...fields });
  const embeddings = useEmbeddings();
  const similarity = rule.type === "similarToStarred";

  return (
    <fieldset className="rule" aria-describedby={error ? `${id}-error` : undefined}>
      <legend>Rule {number}</legend>
      <div className="rule-row">
        <label>
          Mode{" "}
          <select value={rule.kind} onChange={(e) => set({ kind: Number(e.target.value) })}>
            <option value={RuleKind.REQUIRE}>require</option>
            <option value={RuleKind.EXCLUDE}>exclude</option>
            <option value={RuleKind.WEIGHT}>weight</option>
          </select>
        </label>
        <label>
          Type{" "}
          <select value={rule.type} onChange={(e) => set({ type: e.target.value as RuleType })}>
            <option value="age">age</option>
            <option value="location">location</option>
            <option value="title">title</option>
            <option value="salary">salary</option>
            <option value="category">category</option>
            <option value="redFlag">red flag</option>
            {/* A saved Rule keeps its type when embeddings are off. */}
            {(embeddings || similarity) && (
              <option value="similarToStarred">similar to starred</option>
            )}
          </select>
        </label>
        {rule.kind === RuleKind.WEIGHT && (
          <label>
            Weight{" "}
            <input
              className="short"
              inputMode="numeric"
              value={rule.weight}
              onChange={(e) => set({ weight: e.target.value })}
            />
          </label>
        )}
        <button type="button" aria-label={`Remove Rule ${number}`} onClick={onRemove}>
          Remove
        </button>
      </div>
      <Criterion rule={rule} set={set} />
      {similarity && !embeddings && (
        <p>Embeddings are off, so every Job is unknown to this Rule.</p>
      )}
      <label>
        <input
          type="checkbox"
          aria-describedby={`${id}-help`}
          checked={rule.includeUnknown}
          onChange={(e) => set({ includeUnknown: e.target.checked })}
        />{" "}
        include unknown
      </label>
      <small id={`${id}-help`}>{unknownHelp[rule.kind]}</small>
      {error && (
        <p className="rule-error" id={`${id}-error`}>
          {error}
        </p>
      )}
    </fieldset>
  );
}

function Criterion({ rule, set }: { rule: DraftRule; set: (fields: Partial<DraftRule>) => void }) {
  const list = (label: string, field: "countries" | "cities" | "texts" | "titles") => (
    <label className="stacked">
      {label} (one per line)
      <textarea rows={2} value={rule[field]} onChange={(e) => set({ [field]: e.target.value })} />
    </label>
  );
  const check = (label: string, field: "allowRemote" | "notContains") => (
    <label>
      <input
        type="checkbox"
        checked={rule[field]}
        onChange={(e) => set({ [field]: e.target.checked })}
      />{" "}
      {label}
    </label>
  );

  switch (rule.type) {
    case "age":
      return (
        <label>
          Maximum age in days{" "}
          <input
            className="short"
            inputMode="numeric"
            value={rule.maxDays}
            onChange={(e) => set({ maxDays: e.target.value })}
          />
        </label>
      );
    case "location":
      return (
        <>
          {list("Countries", "countries")}
          {list("Cities", "cities")}
          {list("Location text contains", "texts")}
          {check("allow remote", "allowRemote")}
        </>
      );
    case "title":
      return (
        <>
          {list("Title words", "titles")}
          {check("match titles that do not contain them", "notContains")}
        </>
      );
    case "salary":
      return (
        <div className="rule-row">
          <label>
            Minimum yearly salary (optional){" "}
            <input
              inputMode="numeric"
              value={rule.minAmount}
              onChange={(e) => set({ minAmount: e.target.value })}
            />
          </label>
          <label>
            Currency{" "}
            <input
              className="short"
              maxLength={3}
              placeholder="EUR"
              value={rule.currency}
              onChange={(e) => set({ currency: e.target.value })}
            />
          </label>
        </div>
      );
    case "category":
      return (
        <>
          <label>
            Category{" "}
            <select
              value={rule.dimension}
              onChange={(e) =>
                set({ dimension: Number(e.target.value) as CategoryDimension, values: [] })
              }
            >
              {dimensions.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.label}
                </option>
              ))}
            </select>
          </label>
          <div className="rule-row">
            {dimensions
              .find((d) => d.id === rule.dimension)
              ?.values.map((value) => (
                <label key={value}>
                  <input
                    type="checkbox"
                    checked={rule.values.includes(value)}
                    onChange={(e) =>
                      set({
                        values: e.target.checked
                          ? [...rule.values, value]
                          : rule.values.filter((v) => v !== value),
                      })
                    }
                  />{" "}
                  {value}
                </label>
              ))}
          </div>
        </>
      );
    case "similarToStarred":
      return (
        <label>
          Minimum similarity, up to 1{" "}
          <input
            className="short"
            inputMode="decimal"
            value={rule.minSimilarity}
            onChange={(e) => set({ minSimilarity: e.target.value })}
          />
        </label>
      );
    case "redFlag":
      return (
        <div className="rule-row">
          <label>
            Match by{" "}
            <select
              value={rule.flagBy}
              onChange={(e) => set({ flagBy: e.target.value as DraftRule["flagBy"] })}
            >
              <option value="severity">severity</option>
              <option value="id">flag id</option>
            </select>
          </label>
          {rule.flagBy === "id" ? (
            <label>
              Flag id{" "}
              <input value={rule.flagId} onChange={(e) => set({ flagId: e.target.value })} />
            </label>
          ) : (
            <label>
              Minimum severity{" "}
              <select
                value={rule.severity}
                onChange={(e) => set({ severity: Number(e.target.value) as RedFlagSeverity })}
              >
                {severities.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.label}
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>
      );
  }
}
