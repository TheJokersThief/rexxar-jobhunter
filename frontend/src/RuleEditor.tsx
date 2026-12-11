// Connects the drawer to the draft, the results and the actions.
import type { JobsUrl } from "./jobsUrl";
import { type Draft, RuleSetDrawer } from "./RuleSetDrawer";
import type { JobActions } from "./useJobActions";
import type { JobList } from "./useJobList";
import { matching, type RuleDraft } from "./useRuleDraft";
import type { RuleSetChoice } from "./useRuleSetChoice";

type Props = {
  url: JobsUrl;
  choice: RuleSetChoice;
  editor: RuleDraft;
  list: JobList;
  actions: JobActions;
  onClose: () => void;
};

function Preview({ url, editor, list }: Pick<Props, "url" | "editor" | "list">) {
  const { jobs, response } = list;
  if (!editor.complete) return "Preview paused: complete the marked Rules.";
  if (jobs.error) return "No preview.";
  const updating = editor.wanted !== editor.previewJson || jobs.isPlaceholderData;
  if (!response || updating) return "Updating preview…";
  const top = url.trail.length === 0 ? response.jobs[0] : undefined;
  return (
    <>
      <b>{response.totalCount}</b> match
      {top && ` · top: ${top.title || "Untitled posting"} (${top.companyName})`}
    </>
  );
}

export function RuleEditor({ url, choice, editor, list, actions, onClose }: Props) {
  const { selected } = choice;
  const change = (value: Draft) => {
    editor.setDraft(value);
    if (matching(value.rules) !== matching(editor.draft.rules)) url.resetPage();
  };
  return (
    <RuleSetDrawer
      draft={editor.draft}
      draftKey={choice.draftKey}
      errors={editor.errors}
      nameError={editor.nameError}
      busy={actions.busy}
      dirty={editor.dirty}
      saved={selected}
      failure={actions.failure}
      preview={<Preview url={url} editor={editor} list={list} />}
      onChange={change}
      onSave={actions.save}
      onDiscard={() => {
        editor.dropDraft();
        url.resetPage();
      }}
      onNew={() => actions.select("new")}
      onSetDefault={() => selected && actions.setDefault(selected.id)}
      onDelete={() => selected && actions.remove(selected)}
      onClose={onClose}
    />
  );
}
