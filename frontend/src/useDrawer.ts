import { useCallback, useRef, useState } from "react";

// A closed drawer gives the focus back to the button that opened it.
export function useDrawer() {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => {
    setOpen(false);
    opener.current?.focus();
  }, []);
  const toggle = () => (open ? close() : setOpen(true));
  return { open, opener, close, toggle };
}
