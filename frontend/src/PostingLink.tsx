import { Anchor } from "@mantine/core";
import { webUrl } from "./format";

export function PostingLink({ url, title }: { url: string; title: string }) {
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
      Original posting
    </Anchor>
  );
}
