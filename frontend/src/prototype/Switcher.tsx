// PROTOTYPE: floating variant switcher. Hidden in production builds.
import { useEffect } from "react";

export function PrototypeSwitcher({ variants, current, onChange }: { variants: { key: string; name: string }[]; current: string; onChange: (key: string) => void }) {
  const index = Math.max(0, variants.findIndex((v) => v.key === current));
  const go = (delta: number) => onChange((variants[(index + delta + variants.length) % variants.length] as { key: string }).key);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable)) return;
      if (e.key === "ArrowLeft") go(-1);
      if (e.key === "ArrowRight") go(1);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  if (import.meta.env.PROD) return null;
  const v = variants[index] as { key: string; name: string };
  return (
    <div className="proto-switcher">
      <button type="button" onClick={() => go(-1)} aria-label="previous variant">
        ←
      </button>
      <span>
        {v.key} ({v.name})
      </span>
      <button type="button" onClick={() => go(1)} aria-label="next variant">
        →
      </button>
    </div>
  );
}
