import { useEffect } from "react";

export function useTitle(title: string) {
  useEffect(() => {
    document.title = `${title} · Rexxar Jobhunter`;
  }, [title]);
}
