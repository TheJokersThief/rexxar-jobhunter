// Single-key commands of a page. They stay out of the way of typing and of the
// shortcuts of the browser.
import { useEffect, useRef } from "react";

const FIELDS = "input, textarea, select, [contenteditable]";
// A held key repeats these only: a repeated decision would hit the next Jobs.
const REPEATS = ["j", "k"];

export function useKeys(enabled: boolean, keys: Record<string, () => void>) {
  const latest = useRef(keys);
  latest.current = keys;
  useEffect(() => {
    if (!enabled) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return;
      if (event.target instanceof Element && event.target.closest(FIELDS)) return;
      if (event.repeat && !REPEATS.includes(event.key)) return;
      const run = Object.hasOwn(latest.current, event.key) ? latest.current[event.key] : undefined;
      if (!run) return;
      event.preventDefault();
      run();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [enabled]);
}
