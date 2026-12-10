// Small marks that make a row quick to scan.
import { Badge } from "@mantine/core";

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

export function FitMark({ fit }: { fit: string }) {
  const text = fits[fit];
  if (!text) return null;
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

export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 32 32" aria-hidden="true">
      <rect width="32" height="32" rx="7" />
      <path d="M10 25V7h7.5a5.5 5.5 0 0 1 1.6 10.8L24 25h-4.6l-4.3-6.6H14V25zm4-10h3.2a2.3 2.3 0 0 0 0-4.6H14z" />
    </svg>
  );
}
