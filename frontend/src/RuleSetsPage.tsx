// The saved Rule Sets, and the way to create and edit them.
import { Anchor, Badge, Button, Group, Text, Title } from "@mantine/core";
import { useEffect, useRef } from "react";
import { Link } from "react-router";
import type { SavedRuleSet } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { BrokenRuleSet, RuleSetError } from "./JobResults";
import { type JobsUrl, useJobsUrl } from "./jobsUrl";
import { RuleEditor } from "./RuleEditor";
import { useJobActions } from "./useJobActions";
import { useJobList } from "./useJobList";
import { type Drafts, useRuleDraft } from "./useRuleDraft";
import { type RuleSetChoice, useRuleSetChoice } from "./useRuleSetChoice";
import { useTitle } from "./useTitle";

type EditorProps = {
  url: JobsUrl;
  choice: RuleSetChoice;
  drafts: Drafts;
  onClose: () => void;
};

// The editor of All Jobs, whose preview counts the matches of the Rules.
function Editor({ url, choice, drafts, onClose }: EditorProps) {
  const { selected, broken, editable } = choice;
  const editor = useRuleDraft(selected, choice.draftKey, drafts);
  const list = useJobList(url, choice, editor.previewJson);
  const actions = useJobActions(url, editor, selected);
  if (broken && selected) {
    return <BrokenRuleSet set={selected} reason={broken} actions={actions} />;
  }
  if (!editable) return null;
  return (
    <RuleEditor
      url={url}
      choice={choice}
      editor={editor}
      list={list}
      actions={actions}
      onClose={onClose}
    />
  );
}

function Row({ set, current }: { set: SavedRuleSet; current: boolean }) {
  const rules = set.ruleSet?.rules.length ?? 0;
  return (
    <li>
      <Group gap="sm">
        <Anchor
          component={Link}
          id={`rule-set-${set.id}`}
          to={{ search: `?rules=${set.id}` }}
          aria-current={current ? "true" : undefined}
          fw={600}
        >
          {set.name}
        </Anchor>
        {set.isDefault && <Badge size="xs">default</Badge>}
        <Text size="xs" c={set.loadError ? "red" : "dimmed"}>
          {set.loadError ? "does not load" : `${rules} ${rules === 1 ? "Rule" : "Rules"}`}
        </Text>
      </Group>
    </li>
  );
}

function NoRuleSets() {
  return (
    <div>
      <Text fw={600}>No Rule Sets yet</Text>
      <Text mb="sm">
        A Rule Set is a named group of Rules. It filters your Jobs and puts the best first.
      </Text>
      <Button component={Link} to={{ search: "?rules=new" }} variant="filled">
        Create a Rule Set
      </Button>
    </div>
  );
}

// When the editor closes and takes the focus with it, the focus goes to the row
// of its Rule Set, or to the title when the row is gone. A deleted row leaves the
// list only after the editor closes, so the list length is also watched.
function useReturnFocus(open: string | null, length: number) {
  const title = useRef<HTMLHeadingElement>(null);
  const last = useRef(open);
  // biome-ignore lint/correctness/useExhaustiveDependencies: a shorter list can drop the focused row
  useEffect(() => {
    if (open !== null) last.current = open;
    else if (last.current !== null && document.activeElement === document.body) {
      (document.getElementById(`rule-set-${last.current}`) ?? title.current)?.focus();
    }
  }, [open, length]);
  return title;
}

export function RuleSetsPage({ drafts }: { drafts: Drafts }) {
  const url = useJobsUrl();
  const open = url.params.get("rules");
  const choice = useRuleSetChoice(open ?? "");
  const { sets, list } = choice;
  const title = useReturnFocus(open, list.length);
  useTitle("Rule Sets");

  return (
    <div className="jobs-body">
      <div className="jobs-main">
        <Group gap="md" mb="sm">
          <Title order={2} ref={title} tabIndex={-1}>
            Rule Sets
          </Title>
          {list.length > 0 && (
            <Button
              component={Link}
              to={{ search: "?rules=new" }}
              size="compact-sm"
              variant="default"
              ml="auto"
            >
              New Rule Set
            </Button>
          )}
        </Group>
        <RuleSetError sets={sets} jobs={{ data: undefined, error: null }} />
        {sets.isPending && <Text c="dimmed">Loading Rule Sets…</Text>}
        {sets.data && list.length === 0 && open === null && <NoRuleSets />}
        {list.length > 0 && (
          <ul className="plain-list rule-sets">
            {list.map((set) => (
              <Row
                key={String(set.id)}
                set={set}
                current={open !== null && set === choice.selected}
              />
            ))}
          </ul>
        )}
      </div>
      {open !== null && (
        <Editor
          // Another Rule Set is another editor, which takes the focus.
          key={open}
          url={url}
          choice={choice}
          drafts={drafts}
          onClose={() => url.setList("rules", undefined)}
        />
      )}
    </div>
  );
}
