import { Alert } from "@mantine/core";
import { useRef } from "react";
import { IgnoredToast } from "./IgnoredToast";
import { JobResults, Pages, RuleSetError } from "./JobResults";
import { useJobsUrl } from "./jobsUrl";
import { useListPlace } from "./listPlace";
import { RuleEditor } from "./RuleEditor";
import { TopBar } from "./TopBar";
import { useDrawer } from "./useDrawer";
import { useJobActions } from "./useJobActions";
import { useJobList } from "./useJobList";
import { type Drafts, useRuleDraft } from "./useRuleDraft";
import { useRuleSetChoice } from "./useRuleSetChoice";
import { useTitle } from "./useTitle";
import { useTriage } from "./useTriage";

function ListFailure({ message }: { message: string | undefined }) {
  if (message === undefined) return null;
  return (
    <Alert color="red" mb="sm">
      {message}
    </Alert>
  );
}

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
  const listRef = useRef<HTMLElement>(null);
  const triage = useTriage(listRef, actions, list.response?.jobs, showEditor);
  useListPlace(listRef, list.response !== undefined);
  useTitle("Jobs");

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
        <RuleSetError sets={choice.sets} jobs={list.jobs} />
        <ListFailure message={triage.failure} />
        <section ref={listRef} tabIndex={-1} aria-label="Job list">
          <JobResults
            url={url}
            choice={choice}
            list={list}
            actions={actions}
            onIgnore={triage.setIgnored}
          />
        </section>
        <Pages url={url} next={list.response?.nextPageToken} list={listRef} />
        <IgnoredToast
          ref={triage.toastRef}
          job={actions.ignored}
          busy={actions.busy}
          onUndo={(job) => triage.setIgnored(job, false)}
          onClose={triage.close}
        />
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
