// The handle on the inner edge of the drawer. The drawer is on the right, so a
// move to the left makes it wider.
const STEP = 16;

type Props = { value: number; min: number; max: number; onResize: (width: number) => void };

export function DrawerResizer({ value, min, max, onResize }: Props) {
  const keys: Record<string, number> = {
    ArrowLeft: value + STEP,
    ArrowRight: value - STEP,
    Home: min,
    End: max,
  };
  return (
    // biome-ignore lint/a11y/useSemanticElements: an hr cannot be a focusable window splitter
    <div
      className="resizer"
      role="separator"
      aria-label="Width of the Rule Set editor"
      aria-orientation="vertical"
      aria-valuenow={value}
      aria-valuemin={min}
      aria-valuemax={max}
      tabIndex={0}
      onKeyDown={(event) => {
        const next = keys[event.key];
        if (next === undefined) return;
        event.preventDefault();
        onResize(next);
      }}
      onPointerDown={(event) => {
        // No text selection while the pointer drags.
        event.preventDefault();
        event.currentTarget.focus();
        event.currentTarget.setPointerCapture(event.pointerId);
      }}
      onPointerMove={(event) => {
        if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
        const drawer = event.currentTarget.parentElement as HTMLElement;
        onResize(drawer.getBoundingClientRect().right - event.clientX);
      }}
    />
  );
}
