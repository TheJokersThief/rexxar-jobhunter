import { Button } from "@mantine/core";
import { type ReactNode, useId, useState } from "react";

// The controls of a list. A phone keeps them behind one button.
export function Filters({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <>
      <Button
        className="filter-toggle"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
      >
        Filter
      </Button>
      <div id={id} className={open ? "filters open" : "filters"}>
        {children}
      </div>
    </>
  );
}
