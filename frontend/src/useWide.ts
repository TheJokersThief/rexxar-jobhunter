import { useMediaQuery } from "@mantine/hooks";

// A window with room for a list and a reading pane. index.css uses the same
// width for its phone layout.
export const WIDE = "(min-width: 900px)";

export const useWide = () =>
  useMediaQuery(WIDE, false, { getInitialValueInEffect: false }) ?? false;
