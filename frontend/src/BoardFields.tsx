// How the user names a job board: its address, or its ATS and slug.
import { Checkbox, NativeSelect, TextInput } from "@mantine/core";
import { atsKinds } from "./atsKinds";
import { AtsKind } from "./gen/rexxar/company/v1/company_pb";

export type Board = { manual: boolean; url: string; atsKind: AtsKind; slug: string };

export const emptyBoard: Board = { manual: false, url: "", atsKind: AtsKind.GREENHOUSE, slug: "" };

// The request takes one of the two forms, never both.
export const boardRequest = ({ manual, url, atsKind, slug }: Board) =>
  manual ? { url: "", atsKind, slug } : { url, atsKind: AtsKind.UNSPECIFIED, slug: "" };

const kinds = [
  AtsKind.GREENHOUSE,
  AtsKind.LEVER,
  AtsKind.ASHBY,
  AtsKind.PERSONIO,
  AtsKind.WORKABLE,
  AtsKind.SMARTRECRUITERS,
  AtsKind.WORKDAY,
];

type Props = { board: Board; onChange: (board: Board) => void };

function Manual({ board, onChange }: Props) {
  return (
    <>
      <NativeSelect
        label="ATS"
        value={board.atsKind}
        onChange={(e) => onChange({ ...board, atsKind: Number(e.currentTarget.value) })}
      >
        {kinds.map((kind) => (
          <option key={kind} value={kind}>
            {atsKinds[kind]}
          </option>
        ))}
      </NativeSelect>
      <TextInput
        label="Slug"
        required
        withAsterisk={false}
        description={board.atsKind === AtsKind.WORKDAY ? "tenant/wd5/site" : undefined}
        value={board.slug}
        onChange={(e) => onChange({ ...board, slug: e.currentTarget.value })}
      />
    </>
  );
}

export function BoardFields({ board, onChange }: Props) {
  return (
    <>
      {board.manual ? (
        <Manual board={board} onChange={onChange} />
      ) : (
        <TextInput
          label="Job board URL"
          type="url"
          required
          withAsterisk={false}
          w={320}
          maw="100%"
          value={board.url}
          onChange={(e) => onChange({ ...board, url: e.currentTarget.value })}
        />
      )}
      <Checkbox
        label="Enter the ATS and slug by hand"
        checked={board.manual}
        onChange={(e) => onChange({ ...board, manual: e.currentTarget.checked })}
        mb={6}
      />
    </>
  );
}
