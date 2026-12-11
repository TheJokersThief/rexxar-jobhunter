// The text of a posting. The backend marks one block on each line: "## " starts
// a heading, "- " a bullet and "1. " a numbered item. It is only ever shown as
// text, so a posting cannot add HTML to the page.
import { Text } from "@mantine/core";
import { useRef, useState } from "react";

type Block =
  | { kind: "heading" | "paragraph"; line: number; text: string }
  | { kind: "bullets" | "numbers"; line: number; start: number; items: string[] };

type List = Extract<Block, { items: string[] }>;

function toBlock(raw: string, line: number): Block {
  const [, mark, number, text = ""] = /^(## |- |(\d+)\. )?(.*)$/s.exec(raw) ?? [];
  if (!mark) return { kind: "paragraph", line, text };
  if (mark === "## ") return { kind: "heading", line, text };
  const kind = number ? "numbers" : "bullets";
  return { kind, line, start: Number(number ?? 1), items: [text] };
}

// A number that does not follow the last one starts a new list.
const continues = (list: List, next: List) =>
  list.kind === next.kind &&
  (next.kind === "bullets" || next.start === list.start + list.items.length);

function parse(lines: string[]): Block[] {
  const blocks: Block[] = [];
  for (const [line, raw] of lines.entries()) {
    const next = toBlock(raw, line);
    const last = blocks.at(-1);
    if (last && "items" in last && "items" in next && continues(last, next)) {
      last.items.push(...next.items);
    } else {
      blocks.push(next);
    }
  }
  return blocks;
}

// A block that says too little alone: a heading, or a line that does not end a
// sentence, such as "You will:", a posting number or half of a broken line.
const leadsOn = (block: Block) =>
  block.kind === "heading" || (block.kind === "paragraph" && !/[.!?。]["'”’)]?$/.test(block.text));

function Blocks({ blocks }: { blocks: Block[] }) {
  return blocks.map((block) => {
    switch (block.kind) {
      case "heading":
        return <h4 key={block.line}>{block.text}</h4>;
      case "paragraph":
        return <p key={block.line}>{block.text}</p>;
      default: {
        const List = block.kind === "numbers" ? "ol" : "ul";
        return (
          <List key={block.line} start={block.kind === "numbers" ? block.start : undefined}>
            {block.items.map((item, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: the items of one posting do not move.
              <li key={i}>{item}</li>
            ))}
          </List>
        );
      }
    }
  });
}

type Props = {
  text: string;
  // How many lines at the start are about the Company, not the role.
  introLines: number;
  company: string;
};

// Give it a key for each Job, so that another Job starts folded.
export function Description({ text, introLines, company }: Props) {
  const [open, setOpen] = useState(false);
  const toggle = useRef<HTMLButtonElement>(null);
  if (!text) return <Text className="description">No description</Text>;

  const lines = text.split("\n");
  // A heading at the end of the intro belongs to the text after it.
  let split = introLines;
  while (split > 0 && lines[split - 1]?.startsWith("## ")) split--;
  const intro = parse(lines.slice(0, split));
  const role = parse(lines.slice(split));
  const first = role.findIndex((block) => !leadsOn(block));
  const shown = first < 0 ? role.length : first + 1;

  return (
    <div className="description">
      {intro.length > 0 && (
        <details>
          <summary>About {company}</summary>
          <Blocks blocks={intro} />
        </details>
      )}
      <Blocks blocks={open ? role : role.slice(0, shown)} />
      {role.length > shown && (
        <button
          type="button"
          ref={toggle}
          className="more"
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
            // The button moves up a long way when the text folds.
            if (open)
              requestAnimationFrame(() => toggle.current?.scrollIntoView?.({ block: "nearest" }));
          }}
        >
          {open ? "show less" : "show more"}
          <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
            <path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" strokeWidth="1.5" />
          </svg>
        </button>
      )}
    </div>
  );
}
