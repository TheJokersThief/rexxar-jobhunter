import { Anchor } from "@mantine/core";
import { webUrl } from "./format";

type Props = { url: string; title: string; label?: string };

export function PostingLink({ url, title, label = "Original posting" }: Props) {
  const href = webUrl(url);
  if (!href) return null;
  return (
    <Anchor
      size="xs"
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={`Posting for ${title}`}
    >
      {label}
    </Anchor>
  );
}
