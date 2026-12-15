# Rexxar jobhunter

A personal service that collects job listings from company job boards and helps one person find the jobs that fit them.

## Language

**Company**:
An employer the user follows. It has an ATS kind and a slug that locate its job board, and an enabled flag. A disabled Company keeps its history but is not polled.
_Avoid_: Board, Watchlist, Employer

**Job**:
One role at a Company, identified by the Company and the ATS's own job id, or the job URL when the ATS gives no id. It carries the normalized fields. A role reposted under a new id is a new Job.
_Avoid_: Posting, Listing, Opening

**Snapshot**:
One raw payload of a Job as fetched in a Poll. A Job has many Snapshots over time. The Normalizer reads the latest one.
_Avoid_: Raw job, Payload

**Poll**:
One fetch of one Company's job board. A Poll produces Snapshots.
_Avoid_: Crawl, Scrape, Sync

**Open**:
The state of a Job that appeared in the latest successful Poll. A Closed Job returns to Open if it reappears under the same id.
_Avoid_: Active, Live

**Closed**:
The state of a Job that is absent from a successful Poll. A failed Poll never closes a Job. A Closed Job is kept.
_Avoid_: Deleted, Expired

**Category**:
A labelled value on one dimension. Maturity (startup, scale-up, established, old-school) belongs to a Company. Work mode (onsite, hybrid, remote) belongs to a Job.
_Avoid_: Tag, Label

**Red Flag**:
A warning raised on a Job, with a reason and the evidence text. A Job has zero or more. A Red Flag is not a Category. Every Category and Red Flag records its source (rule or LLM). A user override always wins over both.
_Avoid_: Warning, Concern

**Rule**:
One deterministic test or weighted criterion on a Job, such as age, location, title contains, salary listed, or Category. It can have a name.
_Avoid_: Filter, Condition

**Rule Set**:
A named, saved group of Rules. It is evaluated at query time to filter and sort Jobs.
_Avoid_: Profile, Query, Scoring model

**Goals**:
The user's free-text description of an ideal job. Only the optional LLM assessment reads it. Goals are not Rules.
_Avoid_: Preferences, Criteria

**Score**:
The number a Rule Set gives a Job when it is evaluated. It is computed at query time and never stored.
_Avoid_: Rank, Rating

**Assessment**:
The stored result of one LLM run on a Job: Red Flags, Categories and a Fit rating against the Goals. It records the model and prompt version that made it.
_Avoid_: Analysis, Review

**Fit**:
The LLM's rating of how well a Job matches the Goals. Part of an Assessment.
_Avoid_: Match, Suitability

**Override**:
A value the user sets by hand on a Job or Company, such as work mode, maturity, a dismissed Red Flag, or ignore. It is kept apart from computed values and always wins over them.
_Avoid_: Edit, Correction

**Work Item**:
One unit of queued pipeline work, either a poll of one Company or the normalization of one Snapshot.
_Avoid_: Task, Message, Event

**Inbox**:
The New Jobs that are Open and not ignored, best Score first. A Job is New when it was first seen after the Rule Set was last marked as seen, or in the last 3 days when no Rule Set is saved. For the first Rule Set, every Job is New until it is marked as seen.
_Avoid_: Feed, Queue, Unread

**Shortlist**:
The Jobs that the user starred. It keeps Closed Jobs. It has no stages and no notes.
_Avoid_: Favourites, Bookmarks, Saved Jobs

**Applied**:
The Jobs that the user marked as applied for. It is one mark, not a stage. An Applied Job leaves the Inbox and the Shortlist. It keeps Closed Jobs.
_Avoid_: Submitted, Sent
