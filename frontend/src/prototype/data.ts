// PROTOTYPE: throwaway fixtures and a toy rule evaluator. Not production code.
// Question: how should the Jobs list and the Rule Set editor (with live preview) look?

type WorkMode = "remote" | "hybrid" | "onsite" | "unknown";
type Severity = "info" | "warn" | "high";

interface Job {
  id: number;
  title: string;
  company: string;
  maturity: "startup" | "scale-up" | "established" | "old-school" | "unknown";
  department: string;
  location: string;
  workMode: WorkMode;
  workModeSource: "ats" | "keyword" | "unknown";
  salary: { min: number; max: number } | null;
  ageDays: number;
  isNew: boolean;
  closed: boolean;
  ignored: boolean;
  redFlags: { id: string; severity: Severity; evidence: string }[];
}

export type RuleKind = "require" | "exclude" | "weight";
export type RuleType = "age" | "location" | "title" | "salary" | "category" | "redflag";

export interface Rule {
  id: number;
  kind: RuleKind;
  type: RuleType;
  /** Text parameter: location text, title text, category value, or severity. */
  param: string;
  /** Number parameter: max age in days, or minimum salary (0 means just listed). */
  num: number;
  /** For category rules: which dimension. */
  field: "workMode" | "maturity";
  weight: number;
  includeUnknown: boolean;
}

type Outcome = "match" | "nomatch" | "unknown";

interface Breakdown {
  rule: Rule;
  outcome: Outcome;
  points: number;
}

export interface Scored {
  job: Job;
  score: number;
  dropped: boolean;
  breakdown: Breakdown[];
}

const titles = [
  "Senior Backend Engineer",
  "Staff Platform Engineer",
  "Frontend Engineer",
  "Engineering Manager",
  "Data Engineer",
  "Site Reliability Engineer",
  "Security Engineer",
  "Machine Learning Engineer",
  "Principal Engineer",
  "Full Stack Developer",
  "Product Designer",
  "Developer Advocate",
];
const companies: [string, Job["maturity"]][] = [
  ["Northwind", "scale-up"],
  ["Initech", "old-school"],
  ["Hooli", "established"],
  ["Pied Piper", "startup"],
  ["Globex", "established"],
  ["Umbrella", "old-school"],
  ["Stark Labs", "scale-up"],
  ["Tiny Co", "startup"],
];
const departments = ["Engineering", "Platform", "Data", "Security", "Design"];
const locations = ["Remote, Ireland", "Dublin, Ireland", "London, UK", "Berlin, Germany", "New York, USA", "Remote, Europe", "Singapore"];
const flagPool: Job["redFlags"] = [
  { id: "rockstar", severity: "warn", evidence: "we want a rockstar who can wear many hats" },
  { id: "fast-paced", severity: "info", evidence: "thrive in a fast-paced environment" },
  { id: "no-salary", severity: "warn", evidence: "competitive salary" },
  { id: "on-call-24-7", severity: "high", evidence: "must be available for on-call around the clock" },
];

// A tiny deterministic generator so every reload shows the same Jobs.
function rng(seed: number) {
  let s = seed;
  return () => {
    s = (s * 1664525 + 1013904223) % 4294967296;
    return s / 4294967296;
  };
}

export function makeJobs(n = 60): Job[] {
  const r = rng(7);
  const pick = <T,>(xs: readonly T[]): T => xs[Math.floor(r() * xs.length)] as T;
  return Array.from({ length: n }, (_, i) => {
    const [company, maturity] = pick(companies);
    const location = pick(locations);
    const modeRoll = r();
    const workMode: WorkMode = location.startsWith("Remote") ? "remote" : modeRoll < 0.35 ? "hybrid" : modeRoll < 0.7 ? "onsite" : "unknown";
    const hasSalary = r() < 0.45;
    const base = 60 + Math.floor(r() * 90);
    const flags = r() < 0.4 ? [pick(flagPool)] : [];
    const ageDays = Math.floor(r() * r() * 90);
    return {
      id: i + 1,
      title: pick(titles),
      company,
      maturity: r() < 0.1 ? "unknown" : maturity,
      department: pick(departments),
      location,
      workMode,
      workModeSource: workMode === "unknown" ? "unknown" : r() < 0.5 ? "ats" : "keyword",
      salary: hasSalary ? { min: base * 1000, max: (base + 25) * 1000 } : null,
      ageDays,
      isNew: ageDays <= 3,
      closed: r() < 0.08,
      ignored: r() < 0.06,
      redFlags: flags,
    };
  });
}

export const defaultRules: Rule[] = [
  { id: 1, kind: "require", type: "category", field: "workMode", param: "remote", num: 0, weight: 0, includeUnknown: true },
  { id: 2, kind: "exclude", type: "redflag", field: "workMode", param: "high", num: 0, weight: 0, includeUnknown: false },
  { id: 3, kind: "weight", type: "salary", field: "workMode", param: "", num: 100000, weight: 30, includeUnknown: false },
  { id: 4, kind: "weight", type: "title", field: "workMode", param: "staff", num: 0, weight: 20, includeUnknown: false },
  { id: 5, kind: "weight", type: "age", field: "workMode", param: "", num: 14, weight: 15, includeUnknown: false },
];

let nextId = 100;
export function newRule(): Rule {
  return { id: nextId++, kind: "weight", type: "title", field: "workMode", param: "", num: 0, weight: 10, includeUnknown: false };
}

const sevRank: Record<Severity, number> = { info: 1, warn: 2, high: 3 };

const checks: Record<RuleType, (rule: Rule, job: Job) => Outcome> = {
  age: (r, j) => (j.ageDays <= r.num ? "match" : "nomatch"),
  location: (r, j) => (r.param === "" ? "unknown" : j.location.toLowerCase().includes(r.param.toLowerCase()) ? "match" : "nomatch"),
  title: (r, j) => (j.title.toLowerCase().includes(r.param.toLowerCase()) ? "match" : "nomatch"),
  salary: (r, j) => (!j.salary ? "unknown" : j.salary.max >= r.num ? "match" : "nomatch"),
  category: (r, j) => {
    const value = r.field === "workMode" ? j.workMode : j.maturity;
    return value === "unknown" ? "unknown" : value === r.param ? "match" : "nomatch";
  },
  redflag: (r, j) => {
    const min = sevRank[r.param as Severity] ?? 1;
    return j.redFlags.some((f) => sevRank[f.severity] >= min) ? "match" : "nomatch";
  },
};

export function evaluate(rules: Rule[], jobs: Job[]): Scored[] {
  return jobs.map((job) => {
    let score = 0;
    let dropped = false;
    const breakdown: Breakdown[] = rules.map((rule) => {
      const outcome = checks[rule.type](rule, job);
      const counts = outcome === "match" || (outcome === "unknown" && rule.includeUnknown);
      let points = 0;
      if (rule.kind === "require" && !counts) dropped = true;
      if (rule.kind === "exclude" && counts) dropped = true;
      if (rule.kind === "weight" && counts) points = rule.weight;
      score += points;
      return { rule, outcome, points };
    });
    return { job, score, dropped, breakdown };
  });
}

export type SortKey = "score" | "age" | "title";

export function arrange(scored: Scored[], opts: { showClosed: boolean; showIgnored: boolean; sort: SortKey }): Scored[] {
  const rows = scored.filter((s) => !s.dropped && (opts.showClosed || !s.job.closed) && (opts.showIgnored || !s.job.ignored));
  rows.sort((a, b) => {
    if (opts.sort === "title") return a.job.title.localeCompare(b.job.title);
    if (opts.sort === "age") return a.job.ageDays - b.job.ageDays;
    return b.score - a.score || a.job.ageDays - b.job.ageDays;
  });
  return rows;
}

export function describe(rule: Rule): string {
  const w = rule.kind === "weight" ? ` ${rule.weight >= 0 ? "+" : ""}${rule.weight}` : "";
  const unk = rule.includeUnknown ? " (+unknown)" : "";
  switch (rule.type) {
    case "age":
      return `newer than ${rule.num}d${w}${unk}`;
    case "location":
      return `location ~ "${rule.param}"${w}${unk}`;
    case "title":
      return `title has "${rule.param}"${w}${unk}`;
    case "salary":
      return `salary ${rule.num > 0 ? `>= ${rule.num / 1000}k` : "listed"}${w}${unk}`;
    case "category":
      return `${rule.field} = ${rule.param || "?"}${w}${unk}`;
    case "redflag":
      return `red flag >= ${rule.param || "info"}${w}${unk}`;
  }
}

export function money(j: Job): string {
  return j.salary ? `${j.salary.min / 1000}-${j.salary.max / 1000}k` : "no salary";
}
