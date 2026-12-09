// PROTOTYPE: a rule form row, shared by variants A and B only.
import type { Rule, RuleKind, RuleType } from "./data";

export function RuleRow({ rule, onChange, onRemove }: { rule: Rule; onChange: (r: Rule) => void; onRemove: () => void }) {
  const set = <K extends keyof Rule>(k: K, v: Rule[K]) => onChange({ ...rule, [k]: v });
  return (
    <div className="rule-row">
      <select value={rule.kind} onChange={(e) => set("kind", e.target.value as RuleKind)}>
        <option>require</option>
        <option>exclude</option>
        <option>weight</option>
      </select>
      <select value={rule.type} onChange={(e) => set("type", e.target.value as RuleType)}>
        <option>age</option>
        <option>location</option>
        <option>title</option>
        <option>salary</option>
        <option>category</option>
        <option>redflag</option>
      </select>
      {rule.type === "category" && (
        <select value={rule.field} onChange={(e) => set("field", e.target.value as Rule["field"])}>
          <option>workMode</option>
          <option>maturity</option>
        </select>
      )}
      {(rule.type === "age" || rule.type === "salary") && <input type="number" value={rule.num} onChange={(e) => set("num", Number(e.target.value))} />}
      {(rule.type === "location" || rule.type === "title" || rule.type === "category" || rule.type === "redflag") && (
        <input value={rule.param} placeholder={rule.type === "redflag" ? "info|warn|high" : "text"} onChange={(e) => set("param", e.target.value)} />
      )}
      {rule.kind === "weight" && <input className="w" type="number" value={rule.weight} onChange={(e) => set("weight", Number(e.target.value))} />}
      <label title="Count unknown data as a match">
        <input type="checkbox" checked={rule.includeUnknown} onChange={(e) => set("includeUnknown", e.target.checked)} /> ?
      </label>
      <button type="button" onClick={onRemove} aria-label="remove rule">
        ×
      </button>
    </div>
  );
}
