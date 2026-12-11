// The number of Jobs at the top of a list.
import { Text } from "@mantine/core";
import { EvaStatTile } from "./evangelion/stat-tile";
import { useLook } from "./look";

export function ListCount({ count, unit }: { count: number; unit: string }) {
  const [look] = useLook();
  if (look === "evangelion") return <EvaStatTile value={count} unit={unit} />;
  return (
    <Text size="sm" c="dimmed">
      {count} {unit}
    </Text>
  );
}
