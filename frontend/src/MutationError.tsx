export function MutationError({ error }: { error: { message: string } | null }) {
  return error && <p role="alert">{error.message}</p>;
}
