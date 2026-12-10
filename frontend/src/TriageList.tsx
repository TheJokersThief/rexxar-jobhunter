// A page of Jobs with the decisions on them, the Undo of the last one, the way
// to the other pages and, in a wide window, the reading pane and its keys.
import { useMutation } from "@connectrpc/connect-query";
import { Text } from "@mantine/core";
import { type ReactNode, type RefObject, useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router";
import { webUrl } from "./format";
import { type Job, JobService } from "./gen/rexxar/job/v1/job_pb";
import { IgnoredToast } from "./IgnoredToast";
import { Pages } from "./JobResults";
import type { JobsUrl } from "./jobsUrl";
import { KeyHelp } from "./KeyHelp";
import { useListPlace } from "./listPlace";
import { recordLooked } from "./lookedAt";
import { MutationError } from "./MutationError";
import { ReadingPane } from "./ReadingPane";
import { RowsContext } from "./rowsContext";
import type { JobActions } from "./useJobActions";
import { useKeys } from "./useKeys";
import { useMounted } from "./useMounted";
import { useRefresh } from "./useRefresh";
import { useTriage } from "./useTriage";
import { useWide } from "./useWide";

// The server gives this many Jobs on a page.
const PAGE = 50;

type Named = { id: bigint; title: string };

const named = (job: Job): Named => ({ id: job.id, title: job.title || "Untitled posting" });

// The Job of the reading pane lives in the URL.
function useSelection(jobs: Job[] | undefined, split: boolean) {
  const [params, setParams] = useSearchParams();
  const text = params.get("job") ?? "";
  const chosen = /^\d{1,18}$/.test(text) ? BigInt(text) : undefined;
  // An empty list has nothing to read.
  const selected = jobs?.length === 0 ? undefined : (chosen ?? jobs?.[0]?.id);
  // A decision selects when it is done, and the URL can be another one by then.
  const latest = useRef({ params, setParams, selected });
  latest.current = { params, setParams, selected };
  const mounted = useMounted();
  const select = (id: bigint) => {
    if (!mounted.current) return;
    const next = new URLSearchParams(latest.current.params);
    next.set("job", String(id));
    latest.current.setParams(next, { replace: true });
  };

  // When the selected Job leaves the list, the one in its place is selected.
  const place = useRef<{ id: bigint; at: number }>(undefined);
  useEffect(() => {
    if (!split || !jobs || selected === undefined) return;
    const at = jobs.findIndex((job) => job.id === selected);
    if (at >= 0) place.current = { id: selected, at };
    else if (place.current?.id === selected) {
      const next = jobs[Math.min(place.current.at, jobs.length - 1)];
      if (next) select(next.id);
    }
  });

  return { selected, select, isSelected: (id: bigint) => latest.current.selected === id };
}

type Offer = Named & { added: boolean };

const offerMessage = (added: boolean) => (title: string) =>
  added ? `Added "${title}" to your Shortlist.` : `Removed "${title}" from your Shortlist.`;

// Changes of the Shortlist, and the offer to undo the last one. Only one offer
// to undo shows.
function useShortlist(onChanged: (id: bigint) => void, onRestored: (id: bigint) => void) {
  const [offer, setOffer] = useState<Offer>();
  const refresh = useRefresh();
  const change = useMutation(JobService.method.setJobStarred, {
    onSuccess: async (_, request) => {
      recordLooked([request.id ?? 0n]);
      await refresh();
      onChanged(request.id ?? 0n);
    },
  });
  const restore = useMutation(JobService.method.setJobStarred, {
    onSuccess: async (_, request) => {
      await refresh();
      setOffer(undefined);
      // Only a removal that is undone has a Job to go back to.
      if (request.starred) onRestored(request.id ?? 0n);
      else onChanged(request.id ?? 0n);
    },
  });
  const show = (job: Named, added: boolean) => {
    restore.reset();
    setOffer({ ...job, added });
  };
  return {
    offer,
    show,
    clear: () => setOffer(undefined),
    error: change.error ?? restore.error,
    busy: restore.isPending,
    toggle: (job: Job) => {
      if (change.isPending) return;
      change.mutate(
        { id: job.id, starred: !job.starred },
        { onSuccess: () => show(named(job), !job.starred) },
      );
    },
    undo: () => offer && restore.mutate({ id: offer.id, starred: !offer.added }),
  };
}

type Props = {
  url: JobsUrl;
  actions: JobActions;
  // Undefined until the first page is loaded.
  response: { jobs: Job[]; nextPageToken: string; totalCount: number } | undefined;
  // The open Rule editor takes the room of the reading pane.
  editing?: boolean;
  // The list is scored with Rules that are not saved.
  unsaved?: boolean;
  children: (
    onIgnore: (job: Named, ignored: boolean) => void,
    onUnshortlist: (job: Named) => void,
  ) => ReactNode;
};

type Selection = ReturnType<typeof useSelection>;

// The decisions on the Jobs of the list, with the offer to undo the last one.
function useDecisions(
  triage: ReturnType<typeof useTriage>,
  actions: JobActions,
  jobs: Job[] | undefined,
  { select, isSelected }: Selection,
  split: boolean,
) {
  const shortlist = useShortlist(triage.refocus, (id) => {
    if (split) select(id);
    triage.refocus(id, split);
  });

  function onIgnore(job: Named, ignored: boolean) {
    shortlist.clear();
    recordLooked([job.id]);
    const i = jobs?.findIndex((other) => other.id === job.id) ?? -1;
    const next = jobs?.[i + 1] ?? jobs?.[i - 1];
    void triage.setIgnored(job, ignored).then((done) => {
      if (!done || !split) return;
      // An Undo goes back to its Job, and a decision on to the next one.
      if (!ignored) select(job.id);
      else if (isSelected(job.id) && next) select(next.id);
    });
  }

  // A decision on the Shortlist replaces the offer to undo an Ignore.
  function onShortlist<T>(change: (value: T) => void) {
    return (value: T) => {
      actions.dismissIgnored();
      change(value);
    };
  }

  const { offer } = shortlist;
  const busy = offer ? shortlist.busy : actions.busy;

  return {
    onIgnore,
    onUnshortlist: onShortlist((job: Named) => {
      shortlist.show(job, false);
      triage.refocus(job.id);
    }),
    onStar: (job: Job, starred: boolean) =>
      onShortlist(() => shortlist.show(named(job), starred))(undefined),
    onToggle: onShortlist(shortlist.toggle),
    error: shortlist.error,
    busy,
    offered: offer ?? actions.ignored,
    message: offer && offerMessage(offer.added),
    undo: () => {
      if (busy) return;
      if (offer) shortlist.undo();
      else if (actions.ignored) onIgnore(actions.ignored, false);
    },
    close: () => {
      shortlist.clear();
      triage.close();
    },
  };
}

type Keys = {
  enabled: boolean;
  list: RefObject<HTMLElement | null>;
  jobs: Job[] | undefined;
  selection: Selection;
  decide: ReturnType<typeof useDecisions>;
  busy: boolean;
};

// The keys of the list and the reading pane. Returns the state of their help.
function useReadingKeys({ enabled, list, jobs, selection, decide, busy }: Keys) {
  const [help, setHelp] = useState(false);
  const at = jobs?.findIndex((job) => job.id === selection.selected) ?? -1;
  const current = at < 0 ? undefined : jobs?.[at];
  const onCurrent = (run: (job: Job) => void) => () => current && run(current);

  function move(by: number) {
    const job = jobs?.[at < 0 ? 0 : at + by];
    if (!job) return;
    selection.select(job.id);
    list.current?.querySelector<HTMLElement>(`[data-job="${job.id}"] .job-title a`)?.focus();
  }

  useKeys(enabled, {
    j: () => move(1),
    k: () => move(-1),
    s: onCurrent(decide.onToggle),
    x: onCurrent((job) => !busy && decide.onIgnore(named(job), !job.ignored)),
    u: decide.undo,
    o: onCurrent((job) => {
      const href = webUrl(job.url);
      if (href) window.open(href, "_blank", "noopener,noreferrer");
    }),
    "?": () => setHelp((open) => !open),
    Escape: () => setHelp(false),
  });

  return { open: help, toggle: () => setHelp((open) => !open) };
}

export function TriageList(props: Props) {
  const { url, actions, response, editing = false, unsaved = false, children } = props;
  const listRef = useRef<HTMLElement>(null);
  const jobs = response?.jobs;
  const triage = useTriage(listRef, actions, jobs, editing);
  useListPlace(listRef, response !== undefined);
  const wide = useWide();
  const split = wide && !editing;
  const selection = useSelection(jobs, split);
  const { selected } = selection;
  const decide = useDecisions(triage, actions, jobs, selection, split);
  const help = useReadingKeys({
    enabled: split,
    list: listRef,
    jobs,
    selection,
    decide,
    busy: actions.busy,
  });

  const rows = {
    split,
    selected,
    onShortlist: decide.onToggle,
    queue: response && {
      ids: response.jobs.map((job) => String(job.id)),
      start: url.trail.length * PAGE,
      total: response.totalCount,
      unsaved,
    },
  };

  return (
    <>
      {triage.failure !== undefined && (
        <Text role="alert" c="red">
          {triage.failure}
        </Text>
      )}
      <MutationError error={decide.error} />
      <div className={split ? "split" : undefined}>
        <div className="split-list">
          <section ref={listRef} tabIndex={-1} aria-label="Job list">
            <RowsContext value={rows}>
              {children(decide.onIgnore, decide.onUnshortlist)}
            </RowsContext>
          </section>
          <Pages url={url} next={response?.nextPageToken} list={listRef} />
          {split && <KeyHelp open={help.open} onToggle={help.toggle} />}
        </div>
        {split && selected !== undefined && (
          // A new Job starts at its top.
          <ReadingPane
            key={String(selected)}
            id={selected}
            unsaved={unsaved}
            busy={actions.busy}
            onIgnore={(job, ignored) => decide.onIgnore(named(job), ignored)}
            onStar={decide.onStar}
          />
        )}
      </div>
      <IgnoredToast
        ref={triage.toastRef}
        job={decide.offered}
        message={decide.message}
        busy={decide.busy}
        onUndo={decide.undo}
        onClose={decide.close}
      />
    </>
  );
}
