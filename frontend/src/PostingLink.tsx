import { webUrl } from "./format";

export function PostingLink({ url, title }: { url: string; title: string }) {
  const href = webUrl(url);
  if (!href) return null;
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" aria-label={`Posting for ${title}`}>
      Original posting
    </a>
  );
}
