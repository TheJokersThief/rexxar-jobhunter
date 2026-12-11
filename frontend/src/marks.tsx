// Small marks that make a row quick to scan.
import { Badge, type BadgeProps } from "@mantine/core";
import { EvaStatusPlate, type EvaStatusTone } from "./evangelion/status-plate";
import { severityColors } from "./format";
import { useLook } from "./look";

export function CompanyInitial({ name }: { name: string }) {
  return (
    <span className="initial" aria-hidden="true">
      {Array.from(name.trim())[0]?.toUpperCase() ?? "?"}
    </span>
  );
}

// The shape of the circle tells the rating without colour.
const fits: Record<string, string> = {
  strong: "● Strong fit",
  ok: "◐ OK fit",
  weak: "○ Weak fit",
  poor: "○ Poor fit",
};

const fitTones: Record<string, EvaStatusTone> = { strong: "ok", ok: "warn" };

export function FitMark({ fit }: { fit: string }) {
  const [look] = useLook();
  const text = fits[fit];
  if (!text) return null;
  if (look === "evangelion") {
    return <EvaStatusPlate tone={fitTones[fit] ?? "neutral"} label={text} />;
  }
  return (
    <Badge
      size="sm"
      tt="none"
      variant={fit === "strong" ? "filled" : fit === "ok" ? "light" : "outline"}
      color={fit === "weak" || fit === "poor" ? "gray" : undefined}
    >
      {text}
    </Badge>
  );
}

const severityTones: Record<string, EvaStatusTone> = { high: "alert", warn: "warn" };

// The severity of a Red Flag.
export function SeverityMark({
  severity,
  size,
  variant = "light",
  component,
}: {
  severity: string;
  size?: BadgeProps["size"];
  variant?: BadgeProps["variant"];
  component?: "strong";
}) {
  const [look] = useLook();
  if (look === "evangelion") {
    return <EvaStatusPlate tone={severityTones[severity] ?? "neutral"} label={severity} />;
  }
  const props = { size, variant, color: severityColors[severity] ?? "gray" };
  return component ? (
    <Badge component={component} {...props}>
      {severity}
    </Badge>
  ) : (
    <Badge {...props}>{severity}</Badge>
  );
}

export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 32 32" aria-hidden="true">
      <rect width="32" height="32" rx="7" />
      <path d="M10 25V7h7.5a5.5 5.5 0 0 1 1.6 10.8L24 25h-4.6l-4.3-6.6H14V25zm4-10h3.2a2.3 2.3 0 0 0 0-4.6H14z" />
    </svg>
  );
}
