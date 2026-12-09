// PROTOTYPE (throwaway): Jobs list + Rule Set editor with live preview.
// Three variants on one page, switched with ?variant=A|B|C. Stub data, no backend.
import { useMemo, useState } from "react";
import "./prototype.css";
import { type Rule, type SortKey, arrange, defaultRules, evaluate, makeJobs } from "./data";
import { PrototypeSwitcher } from "./Switcher";
import { VariantA, VariantB, VariantC } from "./Variants";

const variants = [
  { key: "A", name: "Editor beside table" },
  { key: "B", name: "Cards + rules drawer" },
  { key: "C", name: "Rule pills + score waterfall" },
];

function currentVariant(): string {
  return new URLSearchParams(window.location.search).get("variant") ?? "A";
}

export function Prototype() {
  const [variant, setVariant] = useState(currentVariant());
  const [rules, setRules] = useState<Rule[]>(defaultRules);
  const [showClosed, setShowClosed] = useState(false);
  const [showIgnored, setShowIgnored] = useState(false);
  const [sort, setSort] = useState<SortKey>("score");
  const jobs = useMemo(() => makeJobs(), []);

  const scored = useMemo(() => evaluate(rules, jobs), [rules, jobs]);
  const rows = useMemo(() => arrange(scored, { showClosed, showIgnored, sort }), [scored, showClosed, showIgnored, sort]);
  const props = { rules, setRules, rows, total: jobs.length, dropped: scored.filter((s) => s.dropped).length, showClosed, setShowClosed, showIgnored, setShowIgnored, sort, setSort };

  const change = (key: string) => {
    const url = new URL(window.location.href);
    url.searchParams.set("variant", key);
    window.history.replaceState({}, "", url);
    setVariant(key);
  };

  return (
    <main className="proto">
      <p className="proto-note">PROTOTYPE · stub data · {jobs.length} Jobs · New badge = first seen within 3 days · * = work mode from keywords · ⚑ = Red Flag</p>
      {variant === "A" && <VariantA {...props} />}
      {variant === "B" && <VariantB {...props} />}
      {variant === "C" && <VariantC {...props} />}
      <PrototypeSwitcher variants={variants} current={variant} onChange={change} />
    </main>
  );
}
