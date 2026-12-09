// How the user names a job board: its address, or its ATS and slug.
import { atsKinds } from "./atsKinds";
import { AtsKind } from "./gen/rexxar/company/v1/company_pb";

export type Board = { manual: boolean; url: string; atsKind: AtsKind; slug: string };

export const emptyBoard: Board = { manual: false, url: "", atsKind: AtsKind.GREENHOUSE, slug: "" };

// The request takes one of the two forms, never both.
export const boardRequest = ({ manual, url, atsKind, slug }: Board) =>
  manual ? { url: "", atsKind, slug } : { url, atsKind: AtsKind.UNSPECIFIED, slug: "" };

const kinds = [AtsKind.GREENHOUSE, AtsKind.LEVER, AtsKind.ASHBY];

type Props = { board: Board; onChange: (board: Board) => void };

function Manual({ board, onChange }: Props) {
  return (
    <>
      <label>
        ATS{" "}
        <select
          value={board.atsKind}
          onChange={(e) => onChange({ ...board, atsKind: Number(e.target.value) })}
        >
          {kinds.map((kind) => (
            <option key={kind} value={kind}>
              {atsKinds[kind]}
            </option>
          ))}
        </select>
      </label>{" "}
      <label>
        Slug{" "}
        <input
          required
          value={board.slug}
          onChange={(e) => onChange({ ...board, slug: e.target.value })}
        />
      </label>
    </>
  );
}

export function BoardFields({ board, onChange }: Props) {
  return (
    <>
      {board.manual ? (
        <Manual board={board} onChange={onChange} />
      ) : (
        <label>
          Job board URL{" "}
          <input
            type="url"
            required
            value={board.url}
            onChange={(e) => onChange({ ...board, url: e.target.value })}
          />
        </label>
      )}{" "}
      <label>
        <input
          type="checkbox"
          checked={board.manual}
          onChange={(e) => onChange({ ...board, manual: e.target.checked })}
        />{" "}
        Enter the ATS and slug by hand
      </label>
    </>
  );
}
