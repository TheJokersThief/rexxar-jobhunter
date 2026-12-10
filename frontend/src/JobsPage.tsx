import { Alert } from "@mantine/core";
import { JobResults, Pages, RuleSetError } from "./JobResults";
import { useJobsUrl } from "./jobsUrl";
import { RuleEditor } from "./RuleEditor";
import { TopBar } from "./TopBar";
import { useDrawer } from "./useDrawer";
import { useJobActions } from "./useJobActions";
import { useJobList } from "./useJobList";
import { type Drafts, useRuleDraft } from "./useRuleDraft";
import { useRuleSetChoice } from "./useRuleSetChoice";

export function JobsPage({ drafts }: { drafts: Drafts }) {
  const url = useJobsUrl();
  const choice = useRuleSetChoice(url.params.get("rules") ?? "");
  const { selected, broken, editable } = choice;
  const editor = useRuleDraft(selected, choice.draftKey, drafts);
  const list = useJobList(url, choice, editor.previewJson);
  const actions = useJobActions(url, editor, selected);
  const drawer = useDrawer();
  const showEditor = drawer.open && editable;
  const seeable = broken || editor.previewJson ? undefined : selected?.id;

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
          seeable={seeable}
          opener={drawer.opener}
          open={drawer.open}
          onToggle={drawer.toggle}
        />
        <RuleSetError sets={choice.sets} />
        {!showEditor && actions.failure !== undefined && (
          <Alert color="red" mb="sm">
            {actions.failure}
          </Alert>
        )}
        <JobResults url={url} choice={choice} list={list} actions={actions} />
        <Pages url={url} next={list.response?.nextPageToken} />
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
