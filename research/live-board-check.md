# Live board check: Lever, Ashby, Greenhouse

Queried on 2026-12-09 against one public board each: Lever `palantir` (309 jobs) and `leverdemo`, Ashby `ashby` (73 jobs), Greenhouse `stripe` (736 jobs). Samples (first 3 jobs) are in `live-board-samples/`. One board per ATS is a small sample.

| Question | Result (queried) |
| --- | --- |
| Ashby per-job id | Present. `id` on 73 of 73 jobs, all unique. `jobUrl` also present. |
| Ashby timestamps | `publishedAt` only. No updated field. |
| Ashby remote and salary | `isRemote` and `workplaceType` present. `compensation` object present on 73 of 73 with `includeCompensation=true`. |
| Lever ids | `id` on every job, unique. |
| Lever timestamps | `createdAt` (epoch ms) present. No `updatedAt`. |
| Lever tags | No tags field. `categories` has `commitment`, `location`, `team`, `allLocations`. |
| Lever work mode | `workplaceType` present: hybrid 193, onsite 115, remote 1 on `palantir`. |
| Lever salary | `salaryRange` on 0 of 309 on `palantir`. Present on `leverdemo`. It is optional per job. |
| Lever pagination | With no `limit`, one request returned all 309 jobs. `limit` and `skip` work (limit=5, skip=5 returned 5). |
| Greenhouse list | `content=true` returns descriptions in the list. Has `first_published`, `updated_at`, `departments`, `offices`, `location.name`, `internal_job_id`. 736 jobs in one response. |
| Greenhouse salary | Per-job call with `pay_transparency=true` returns `pay_input_ranges`. It was empty for the one job tested. Not enough to judge coverage. |
| Greenhouse work mode | No remote flag. Free-text `location.name` only. |

## Not checked
- Greenhouse `pay_input_ranges` coverage across many jobs.
- Behavior of Lever EU host and very large boards (over 1,000 jobs).
- Rate limiting under repeated polling.
