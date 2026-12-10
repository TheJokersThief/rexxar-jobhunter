import { VisuallyHidden } from "@mantine/core";
import { type Rule, RuleKind } from "./gen/rexxar/rules/v1/rules_pb";

const NAMES = ["no match", "weak match", "good match", "strong match"];

// 0 to 3: the share of the points that the weight Rules can give.
export function strength(score: number, rules: Rule[]) {
  const most = rules.reduce(
    (sum, rule) => (rule.kind === RuleKind.WEIGHT && rule.weight > 0 ? sum + rule.weight : sum),
    0,
  );
  if (most === 0 || score <= 0) return 0;
  return Math.min(3, Math.ceil((score * 3) / most));
}

// The Score, with bars that tell its strength by their number and not only by
// their colour. rules are undefined when no Rule Set applies.
export function ScoreMark({ score, rules }: { score: bigint; rules: Rule[] | undefined }) {
  if (!rules) {
    return (
      <span className="score" title="No Rule Set gives a Score yet">
        <VisuallyHidden>Score </VisuallyHidden>–
      </span>
    );
  }
  const level = strength(Number(score), rules);
  return (
    <span className={`score level-${level}`} title="Score">
      {String(score)}
      <span className="bars" role="img" aria-label={NAMES[level]}>
        {[1, 2, 3].map((bar) => (
          <span key={bar} className={bar <= level ? "on" : undefined} />
        ))}
      </span>
    </span>
  );
}
