// A board is read and shown first. Only a confirmation saves the Company.

import { useMutation } from "@connectrpc/connect-query";
import { Button, Fieldset, Group, Text, TextInput } from "@mantine/core";
import { type FormEvent, useState } from "react";
import { type Board, BoardFields, boardRequest, emptyBoard } from "./BoardFields";
import { BoardPreview } from "./BoardPreview";
import { CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { MutationError } from "./MutationError";
import { useRefresh } from "./useRefresh";

export function AddCompanyForm() {
  const [board, setBoard] = useState(emptyBoard);
  const [name, setName] = useState("");
  const refresh = useRefresh();
  const preview = useMutation(CompanyService.method.previewCompany);
  const add = useMutation(CompanyService.method.addCompany, {
    onSuccess: () => {
      setBoard(emptyBoard);
      setName("");
      preview.reset();
      return refresh();
    },
  });
  // A confirmation must add the board that was previewed.
  const change = (next: Board) => {
    setBoard(next);
    preview.reset();
    add.reset();
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    add.reset();
    preview.mutate(boardRequest(board));
  };
  const busy = preview.isPending || add.isPending;

  return (
    <form aria-label="Add a Company" onSubmit={submit}>
      <Fieldset legend="Add a Company" disabled={busy} p="sm" mb="sm">
        <Group gap="sm" align="end">
          <BoardFields board={board} onChange={change} />
          <TextInput
            label="Name (optional)"
            value={name}
            onChange={(e) => setName(e.currentTarget.value)}
          />
          <Button type="submit" variant="filled">
            {preview.isPending ? "Reading the board…" : "Preview"}
          </Button>
        </Group>
      </Fieldset>
      <MutationError error={preview.error ?? add.error} />
      {preview.data && (
        <BoardPreview
          board={preview.data}
          busy={busy}
          onConfirm={() => add.mutate({ ...boardRequest(board), name })}
        />
      )}
      {add.data && (
        <Text role="status" size="sm" mb="sm">
          Added {add.data.company?.name}: {add.data.postingsFound} postings found
        </Text>
      )}
    </form>
  );
}
