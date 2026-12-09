import { useQueryClient } from "@tanstack/react-query";

// Reloads everything after a change. A mutation stays pending until it is done,
// so its control cannot be used on old data.
export function useRefresh() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries();
}
