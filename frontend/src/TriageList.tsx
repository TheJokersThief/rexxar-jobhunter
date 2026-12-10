// A page of Jobs with Ignore, the Undo of Ignore and of a removal from the
// Shortlist, and the way to the other pages.
import { useMutation } from "@connectrpc/connect-query";
import { Text } from "@mantine/core";
import { type ReactNode, useRef, useState } from "react";
import { type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { IgnoredToast } from "./IgnoredToast";
import { Pages } from "./JobResults";
import type { JobsUrl } from "./jobsUrl";
import { useListPlace } from "./listPlace";
import { MutationError } from "./MutationError";
import type { JobActions } from "./useJobActions";
import { useRefresh } from "./useRefresh";
import { useTriage } from "./useTriage";

type Props = {
  url: JobsUrl;
  actions: JobActions;
  // Undefined until the first page is loaded.
  response: { jobs: Job[]; nextPageToken: string } | undefined;
  children: (
    onIgnore: ReturnType<typeof useTriage>["setIgnored"],
    onUnshortlist: (job: { id: bigint; title: string }) => void,
  ) => ReactNode;
};

const removedMessage = (title: string) => `Removed "${title}" from your Shortlist.`;

export function TriageList({ url, actions, response, children }: Props) {
  const listRef = useRef<HTMLElement>(null);
  const triage = useTriage(listRef, actions, response?.jobs);
  useListPlace(listRef, response !== undefined);
  // The Job that left the Shortlist last. Only one offer to undo shows.
  const [removed, setRemoved] = useState<{ id: bigint; title: string }>();
  const refresh = useRefresh();
  const restore = useMutation(JobService.method.setJobStarred, {
    onSuccess: async (_, request) => {
      await refresh();
      setRemoved(undefined);
      triage.refocus(request.id ?? 0n);
    },
  });

  function onIgnore(job: { id: bigint; title: string }, ignored: boolean) {
    setRemoved(undefined);
    triage.setIgnored(job, ignored);
  }

  function onUnshortlist(job: { id: bigint; title: string }) {
    restore.reset();
    setRemoved(job);
    triage.refocus(job.id);
  }
  return (
    <>
      {triage.failure !== undefined && (
        <Text role="alert" c="red">
          {triage.failure}
        </Text>
      )}
      <MutationError error={restore.error} />
      <section ref={listRef} tabIndex={-1} aria-label="Job list">
        {children(onIgnore, onUnshortlist)}
      </section>
      <Pages url={url} next={response?.nextPageToken} list={listRef} />
      <IgnoredToast
        ref={triage.toastRef}
        job={removed ?? actions.ignored}
        message={removed && removedMessage}
        busy={removed ? restore.isPending : actions.busy}
        onUndo={(job) =>
          removed ? restore.mutate({ id: job.id, starred: true }) : triage.setIgnored(job, false)
        }
        onClose={() => {
          setRemoved(undefined);
          triage.close();
        }}
      />
    </>
  );
}
