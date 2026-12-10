import { Button, Paper, Text } from "@mantine/core";
import { atsKinds } from "./atsKinds";
import type { PreviewCompanyResponse } from "./gen/rexxar/company/v1/company_pb";

type Props = { board: PreviewCompanyResponse; busy: boolean; onConfirm: () => void };

export function BoardPreview({ board, busy, onConfirm }: Props) {
  return (
    <Paper className="preview" p="sm" mb="sm">
      <Text role="status" size="sm" fw={600}>
        {atsKinds[board.atsKind]}: {board.slug}, {board.postingsFound} postings found
      </Text>
      <ul className="list" aria-label="Some of the postings">
        {Object.entries(board.titles).map(([position, title]) => (
          <li key={position}>{title}</li>
        ))}
      </ul>
      {board.alreadyExists ? (
        <Text size="sm">This job board was added before</Text>
      ) : (
        <Button variant="filled" mt="sm" disabled={busy} onClick={onConfirm}>
          Confirm and add
        </Button>
      )}
    </Paper>
  );
}
