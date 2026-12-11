// The width of the editor drawer, which this browser remembers.
import { useState } from "react";

const KEY = "rexxar.drawerWidth";
const DEFAULT = 420;
const MIN = 320;
const MAX = 800;

// The list keeps at least 40% of the window.
const most = () => Math.max(MIN, Math.min(MAX, Math.round(window.innerWidth * 0.6)));

function stored() {
  try {
    return Number(localStorage.getItem(KEY)) || DEFAULT;
  } catch {
    return DEFAULT;
  }
}

export function useDrawerWidth() {
  const [wanted, setWanted] = useState(stored);
  const max = most();
  const clamp = (width: number) => Math.round(Math.min(max, Math.max(MIN, width)));
  return {
    value: clamp(wanted),
    min: MIN,
    max,
    onResize: (width: number) => {
      const next = clamp(width);
      setWanted(next);
      try {
        localStorage.setItem(KEY, String(next));
      } catch {
        // A full or closed storage only loses the width.
      }
    },
  };
}
