import { JobResults, RuleSetError } from "./JobResults";
import { useJobsUrl } from "./jobsUrl";
import { RuleEditor } from "./RuleEditor";
import { TopBar } from "./TopBar";
import { TriageList } from "./TriageList";
import { useDrawer } from "./useDrawer";
import { useJobActions } from "./useJobActions";
import { useJobList } from "./useJobList";
import { type Drafts, useRuleDraft } from "./useRuleDraft";
import { useRuleSetChoice } from "./useRuleSetChoice";
import { useTitle } from "./useTitle";

export function JobsPage({ drafts }: { drafts: Drafts }) {
  const url = useJobsUrl();
  const choice = useRuleSetChoice(url.params.get("rules") ?? "");
  const { selected, editable } = choice;
  const editor = useRuleDraft(selected, choice.draftKey, drafts);
  const list = useJobList(url, choice, editor.previewJson);
  const actions = useJobActions(url, editor, selected);
  const drawer = useDrawer();
  const showEditor = drawer.open && editable;
  useTitle("All Jobs");

  return (
    <div className="jobs-body">
      <div className="jobs-main">
        <TopBar
          url={url}
          choice={choice}
          actions={actions}
          total={list.response?.totalCount}
          dirty={editor.dirty}
          updating={list.jobs.isPlaceholderData}
          opener={drawer.opener}
          open={drawer.open}
          onToggle={drawer.toggle}
        />
        <RuleSetError sets={choice.sets} jobs={list.jobs} />
        <TriageList
          url={url}
          actions={actions}
          response={list.response}
          editing={showEditor}
          unsaved={list.jobs.data?.isDefinition}
        >
          {(onIgnore) => (
            <JobResults
              url={url}
              choice={choice}
              list={list}
              actions={actions}
              onIgnore={onIgnore}
            />
          )}
        </TriageList>
      </div>
      {showEditor && (
        <RuleEditor
          url={url}
          choice={choice}
          editor={editor}
          list={list}
          actions={actions}
          onClose={drawer.close}
        />
      )}
    </div>
  );
}
