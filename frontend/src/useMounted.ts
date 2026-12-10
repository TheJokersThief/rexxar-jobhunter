import { type RefObject, useEffect, useRef } from "react";

// Says in a late callback if its page is still open. A navigation from a closed
// page would take the user back to it.
export function useMounted(): RefObject<boolean> {
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  return mounted;
}
