import { Title } from "@mantine/core";
import { type Job, RuleOutcome } from "./gen/rexxar/job/v1/job_pb";
import { type Rule, RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import { describe } from "./ruleDraft";

const outcomes: Record<number, [string, string]> = {
  [RuleOutcome.MATCHED]: ["✓", "Matched"],
  [RuleOutcome.NOT_MATCHED]: ["✕", "Not matched"],
  [RuleOutcome.UNKNOWN]: ["?", "Unknown"],
};

const kinds: Record<number, string> = {
  [RuleKind.REQUIRE]: "Required: ",
  [RuleKind.EXCLUDE]: "Excludes: ",
};

const signed = (points: number) => (points > 0 ? `+${points}` : String(points));

// Every Rule of the Rule Set with what it found on the Job, in its order.
export function WhyScore({ job, rules }: { job: Job; rules: Rule[] }) {
  if (rules.length === 0) return null;
  return (
    <section aria-label="Why this Score">
      <Title order={3} mb="xs">
        Why this Score: {String(job.score)}
      </Title>
      <ul className="plain-list why">
        {job.matches.map((match, i) => {
          const rule = rules[i];
          if (!rule) return null;
          const [mark, word] = outcomes[match.outcome] ?? ["?", "Unknown"];
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: matches follow the Rules, which have no id
            <li key={i} className={match.outcome === RuleOutcome.MATCHED ? "matched" : undefined}>
              <span aria-hidden="true">{mark}</span>
              <span className="visually-hidden">{word}: </span>
              <span>
                {kinds[rule.kind]}
                {rule.name ? `${rule.name} (${describe(rule)})` : describe(rule)}
              </span>
              <span className="points">
                {rule.kind === RuleKind.WEIGHT ? signed(match.points) : ""}
              </span>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
