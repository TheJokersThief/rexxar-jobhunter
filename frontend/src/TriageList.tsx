// A page of Jobs with Ignore, its Undo and the way to the other pages.
import { Text } from "@mantine/core";
import { type ReactNode, useRef } from "react";
import type { Job } from "./gen/rexxar/job/v1/job_pb";
import { IgnoredToast } from "./IgnoredToast";
import { Pages } from "./JobResults";
import type { JobsUrl } from "./jobsUrl";
import { useListPlace } from "./listPlace";
import type { JobActions } from "./useJobActions";
import { useTriage } from "./useTriage";

type Props = {
  url: JobsUrl;
  actions: JobActions;
  // Undefined until the first page is loaded.
  response: { jobs: Job[]; nextPageToken: string } | undefined;
  children: (onIgnore: ReturnType<typeof useTriage>["setIgnored"]) => ReactNode;
};

export function TriageList({ url, actions, response, children }: Props) {
  const listRef = useRef<HTMLElement>(null);
  const triage = useTriage(listRef, actions, response?.jobs);
  useListPlace(listRef, response !== undefined);
  return (
    <>
      {triage.failure !== undefined && (
        <Text role="alert" c="red">
          {triage.failure}
        </Text>
      )}
      <section ref={listRef} tabIndex={-1} aria-label="Job list">
        {children(triage.setIgnored)}
      </section>
      <Pages url={url} next={response?.nextPageToken} list={listRef} />
      <IgnoredToast
        ref={triage.toastRef}
        job={actions.ignored}
        busy={actions.busy}
        onUndo={(job) => triage.setIgnored(job, false)}
        onClose={triage.close}
      />
    </>
  );
}
