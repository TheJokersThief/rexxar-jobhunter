import { atsKinds } from "./atsKinds";
import type { PreviewCompanyResponse } from "./gen/rexxar/company/v1/company_pb";

type Props = { board: PreviewCompanyResponse; busy: boolean; onConfirm: () => void };

export function BoardPreview({ board, busy, onConfirm }: Props) {
  return (
    <div className="preview">
      <p role="status">
        {atsKinds[board.atsKind]}: {board.slug}, {board.postingsFound} postings found
      </p>
      <ul aria-label="Some of the postings">
        {Object.entries(board.titles).map(([position, title]) => (
          <li key={position}>{title}</li>
        ))}
      </ul>
      {board.alreadyExists ? (
        <p>This job board was added before</p>
      ) : (
        <button type="button" disabled={busy} onClick={onConfirm}>
          Confirm and add
        </button>
      )}
    </div>
  );
}
