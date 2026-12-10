// A sideways swipe with a finger or a pen, as a shortcut for two buttons.
import { type MouseEvent, type PointerEvent, useRef } from "react";

// How far a swipe must go, and how much more sideways than up or down.
const FAR = 80;
const FLAT = 2;

export function useSwipe(enabled: boolean, onLeft: () => void, onRight: () => void) {
  const start = useRef<{ id: number; x: number; y: number }>(undefined);
  const swiped = useRef(false);
  const offset = (event: PointerEvent) => {
    const from = start.current;
    if (from?.id !== event.pointerId) return undefined;
    return { x: event.clientX - from.x, y: event.clientY - from.y };
  };
  const move = (element: HTMLElement, x: number) => {
    element.style.transform = x ? `translateX(${x}px)` : "";
  };
  const end = (event: PointerEvent<HTMLElement>) => {
    start.current = undefined;
    move(event.currentTarget, 0);
  };
  if (!enabled) return {};
  return {
    onPointerDown: (event: PointerEvent) => {
      swiped.current = false;
      // A zoomed page is moved sideways with the finger, which is no decision.
      if (event.pointerType === "mouse" || (window.visualViewport?.scale ?? 1) > 1) return;
      start.current = { id: event.pointerId, x: event.clientX, y: event.clientY };
    },
    onPointerMove: (event: PointerEvent<HTMLElement>) => {
      const by = offset(event);
      if (by && Math.abs(by.x) > Math.abs(by.y) * FLAT) move(event.currentTarget, by.x);
    },
    onPointerUp: (event: PointerEvent<HTMLElement>) => {
      const by = offset(event);
      if (!by) return;
      end(event);
      if (Math.abs(by.x) < FAR || Math.abs(by.x) <= Math.abs(by.y) * FLAT) return;
      swiped.current = true;
      if (by.x < 0) onLeft();
      else onRight();
    },
    onPointerCancel: end,
    // The finger that swiped must not also open the Job.
    onClickCapture: (event: MouseEvent) => {
      if (!swiped.current) return;
      swiped.current = false;
      event.preventDefault();
      event.stopPropagation();
    },
  };
}
