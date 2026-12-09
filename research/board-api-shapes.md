# Board API shapes: Greenhouse, Lever, Ashby

Question: for each ATS, what are the public job-board endpoint, pagination, rate limits, and fields? Which fields are missing on one ATS but present on another?

Research date: 2026-12-09. Sources are official docs only. "Not documented" means the page does not say it. It does not mean the API lacks the feature.

Sources:

- Greenhouse: https://docs.greenhouse.io/job-board.html (the old developers.greenhouse.io URL redirects here)
- Lever: https://github.com/lever/postings-api/blob/master/README.md
- Ashby: https://developers.ashbyhq.com/docs/public-job-posting-api

## Endpoints

| | Greenhouse | Lever | Ashby |
|---|---|---|---|
| List | `GET https://boards-api.greenhouse.io/v1/boards/{board_token}/jobs` | `GET https://api.lever.co/v0/postings/{SITE}` (EU: `api.eu.lever.co`) | `GET https://api.ashbyhq.com/posting-api/job-board/{JOB_BOARD_NAME}` |
| Single job | `.../jobs/{job_id}` | `.../postings/{SITE}/{POSTING-ID}` (JSON only) | None documented. The list returns all jobs. |
| Board identifier | Job Board URL token | Lever site name | Last part of the hosted job board URL |
| Auth for reads | Not specified for GET. Only the application POST needs Basic Auth. | Not documented for GET. Only the application POST needs an API key. | Not specified |

Lever is HTTPS only. Lever has a separate EU host, so the adapter must know the region of each board.

## Pagination

- Greenhouse: not documented for jobs, departments, or offices. Only the education endpoints use `page`.
- Lever: `skip` and `limit` query parameters on the list endpoint.
- Ashby: not documented.

## Rate limits

- Greenhouse: the docs say only that requests "may be rate limited". No thresholds or headers.
- Lever: the only documented limit is for application POSTs. More than 2 per second returns `429`. Limits may change without notice. No GET limit is documented.
- Ashby: not documented.

## Query options that change the response

- Greenhouse: `content=true` on the list adds `content`, `departments`, `offices`. On a single job, `questions=true` adds application questions and `pay_transparency=true` adds pay ranges.
- Lever: filters `location`, `commitment`, `team`, `department`, `level` (values are case-sensitive, multiple values are OR'ed). Also `mode` (json, html, iframe) and `group`.
- Ashby: `includeCompensation=true` adds compensation data.

## Fields

| Need | Greenhouse | Lever | Ashby |
|---|---|---|---|
| Title | `title` | `text` | `title` |
| Location | `location.name`. Offices via `offices[].location` (needs `content=true`). | `categories.location`, `categories.allLocations`, `country` | `location`, `secondaryLocations[]`, `address.postalAddress` |
| Remote flag | Not documented. No `remote` field. | `workplaceType`: `unspecified`, `on-site`, `remote`, `hybrid` | `isRemote` (boolean, true for Remote or Hybrid) and `workplaceType`: `OnSite`, `Remote`, `Hybrid` |
| Department | `departments[]` with `id`, `name`, `parent_id`, `child_ids` (needs `content=true`) | `categories.department`, `categories.team` | `department`, `team` (strings) |
| Tags | Not documented. `metadata` holds custom fields. | Not documented on the README page | Not documented |
| Description | `content` (needs `content=true`) | `description`, `descriptionPlain`, `descriptionBody`, `opening`, `additional`, `lists[]` | `descriptionHtml`, `descriptionPlain` |
| Salary | `pay_input_ranges[]` (`min_cents`, `max_cents`, `currency_type`, `title`, `blurb`). Single-job endpoint with `pay_transparency=true`. | `salaryRange` (`currency`, `interval`, `min`, `max`), `salaryDescription`, `salaryDescriptionPlain`. Optional. | `compensation` (`compensationTierSummary`, `compensationTiers[]`, `summaryComponents[]` with `minValue`, `maxValue`, `currencyCode`, `interval`). Needs `includeCompensation=true`. |
| Created timestamp | Not documented. `first_published` on the single job only. | Not documented on the README page | Not documented |
| Updated timestamp | `updated_at` | Not documented on the README page | `publishedAt` (last published time, not a true update time) |
| Employment type | Not documented | `categories.commitment` | `employmentType`: `FullTime`, `PartTime`, `Intern`, `Contract`, `Temporary` |
| Job URL | `absolute_url` | `hostedUrl`, `applyUrl` | `jobUrl`, `applyUrl` |
| Stable ID | `id`, `internal_job_id`, `requisition_id` | `id` | No `id` field documented |
| Other | `language`; `company_name` and `application_deadline` (single job) | | `isListed` (false means direct link only) |

## Cross-ATS gaps

- Remote flag: present on Lever (`workplaceType`) and Ashby (`isRemote`, `workplaceType`). Missing on Greenhouse. For Greenhouse, remote must be inferred from `location.name` or `metadata`.
- Created timestamp: not documented on any of the three. Greenhouse has `first_published` on the single-job endpoint only. Store our own first-seen time.
- Updated timestamp: only Greenhouse (`updated_at`) documents a real one. Ashby has `publishedAt`. Lever documents none on the README page.
- Tags: not documented on any of the three.
- Salary: all three can carry it, in three shapes. Greenhouse uses cents and needs a per-job call. Lever uses plain numbers and the field is optional. Ashby needs a query flag. Salary can be absent on any ATS.
- Department: Greenhouse gives a hierarchy (`parent_id`, `child_ids`) and needs `content=true`. Lever and Ashby give flat strings. Both also have `team`.
- Employment type: present on Lever and Ashby. Not documented on Greenhouse.
- Stable job ID: Greenhouse and Lever document `id`. Ashby documents none. Use `jobUrl` or `applyUrl` as the key for Ashby until verified.
- Pagination: only Lever documents it. Greenhouse and Ashby appear to return the full list in one call.
- Description: Greenhouse needs `content=true` on the list. The others include it by default.

## Open points to verify with a live call

The docs are silent on these. Check them against a real board before relying on them:

- Whether the Greenhouse and Ashby lists return all jobs for large boards.
- Whether Lever returns created or updated timestamps and tags in practice (the README does not list them).
- Whether the Ashby response has a per-job `id`.
- Real rate-limit behaviour of all three for GET requests.
- Ashby docs disagree with themselves on where `compensation` sits (top level in the example, `jobs[].compensation` in the field table).
