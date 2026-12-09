# Workday feasibility

Question (issue #11): can Workday career sites be fetched reliably without an official API? Record the endpoint pattern, authentication needs, stability, terms-of-use concerns, and how much the shape differs from the other three ATSes.

Research date: 2026-12-09.

## Labels used

- **Primary**: a source owned by Workday, or a live response from a Workday-hosted site.
- **Observed**: I made the request myself on the research date. Another run can give different results.
- **Unofficial**: a third-party source, mostly scraper vendors. Treat it as a hint, not a fact.

## Short answer

- Yes, a public JSON endpoint exists. Workday does not document it. It is the same endpoint that the career-site web page calls itself.
- It needs no login. The same pattern works across tenants.
- Stability is the weak point. There is no contract, and the site throttles hard. A fetch can fail with HTTP 429 and a captcha page after only a few requests.
- Terms of use do not clearly forbid this for customer career sites, but they do forbid scraping of Workday's own sites. Legal risk is unclear. This is not legal advice.
- The shape differs from the other three ATSes in three ways: each employer has its own site, the list and the detail are two separate calls, and the dates and filters are in the Workday format.

## Endpoint pattern

Status: **Observed** (one live tenant) and **Unofficial** (scraper vendors). No official Workday document describes it.

A career site URL looks like `https://<tenant>.<wdN>.myworkdayjobs.com/<site>`. Here `wdN` is a data-centre label such as `wd5`.

The site's own front end calls a JSON API under `/wday/cxs/`:

| Call | Method and path |
| --- | --- |
| List and search | `POST /wday/cxs/<tenant>/<site>/jobs` |
| Job detail | `GET /wday/cxs/<tenant>/<site>/job/<externalPath>` |

Observed on `nvidia.wd5.myworkdayjobs.com`, site `NVIDIAExternalCareerSite`:

- Request body: `{"appliedFacets":{},"limit":2,"offset":0,"searchText":"engineer"}`. The response was HTTP 200 with `Content-Type: application/json`.
- The response has `total` (2000 in the test), `jobPostings`, and `facets`.
- Each posting has only `title`, `externalPath`, `locationsText` (for example "2 Locations"), `postedOn` (relative text such as "Posted Yesterday"), and `bulletFields` (the requisition ID).
- Unofficial sources say a `GET` on the `/jobs` path returns HTTP 400. My GET returned HTTP 429 because of throttling, so I could not confirm 400.
- Facets have a `facetParameter` (for example `jobFamilyGroup`), a `descriptor`, and values with an opaque `id` and a `count`. Filters go back into `appliedFacets` by those ids.
- The description, the exact date and the full location list are not in the list response. They need one detail call for each job. I could not confirm the detail response shape, because the detail call was throttled (see Stability). Unofficial sources say it holds the description and requisition data.

The user must copy the `<tenant>` and `<site>` values from a career-site URL. There is no directory.

Sources:

- Live responses from `https://nvidia.wd5.myworkdayjobs.com/wday/cxs/nvidia/NVIDIAExternalCareerSite/jobs` (Observed, 2026-12-09).
- Unofficial: scraper listings that describe the same pattern, for example <https://apify.com/localwire/workday-jobs.md> and <https://apify.com/makerio/workday-jobs-api.md>. They say the endpoint is public, has no authentication, and is the same for every tenant.

## Authentication

- None for the list call (Observed: HTTP 200 with no cookie or token sent).
- The server sets session cookies (`PLAY_SESSION`, `wd-browser-id`, `CALYPSO_SESSION`) and Cloudflare cookies on the response. The list call did not need them in my single test.
- Workday's official APIs (web services and REST) need a credential that only the customer tenant can issue. A job seeker cannot get one. The docs are in Workday Community, which needs a login, so I could not read them. See Official APIs.

## Stability

Status: **Observed**, small sample. Treat it as a warning, not a measurement.

- The first POST succeeded. The next requests to the same host, sent within a few seconds (a GET, two POSTs with `limit` 20 and 21, a sitemap fetch with a wrong path case, and a detail call), all returned HTTP 429. The body of a 429 is an HTML page with a captcha box, not JSON.
- So a client must pace itself, check the content type, and treat a 429 as a signal to back off for a long time. It must not retry fast.
- I did not find the real `limit` maximum. Unofficial sources say 20 is the largest page size. I could not confirm it.
- No contract exists. Workday can change the path, the body or the response shape without notice. Each tenant can also rename its site.
- Tenants run on different `wdN` hosts, so store the host with the tenant.
- The `total` field can be capped (it said 2000 for NVIDIA). This is unverified.

## robots.txt and sitemap

Status: **Primary** and **Observed**.

The robots.txt of the NVIDIA tenant:

```
Sitemap: https://nvidia.wd5.myworkdayjobs.com/NVIDIAExternalCareerSite/siteMap.xml

User-agent: *
Allow: /NVIDIAExternalCareerSite/
Disallow: /NVIDIAExternalCareerSiteResearch/
Disallow: /talentcommunity/
Disallow: /NVIDIARecruitAds/
Disallow: /refreshFacet/
```

- `/wday/cxs/` is not in any Disallow rule. The rules do not forbid it. They also do not name it as allowed, because the `Allow` rule covers only the `/NVIDIAExternalCareerSite/` path prefix.
- The sitemap is offered to crawlers on purpose. It lists job page URLs (`<loc>` plus an `en-US` alternate). It returned HTTP 200 and 100 URLs in my test, for a site with a reported total of 2000. The sitemap may be paged or capped. I did not check.
- The sitemap URL is case-sensitive: `siteMap.xml` worked as listed in robots.txt.
- The sitemap gives job URLs only, with no title, description or date. It is a good way to detect new postings. It still needs a detail fetch for the content.
- Each tenant has its own robots.txt. Read it for each tenant.

## Terms of use

Status: **Primary** for the text. My reading of the scope is not legal advice.

Source: Workday Online Terms of Service, last updated 08/13/2026, <https://workday.com/en-us/legal/site-terms.html>.

- Scope: `www.workday.com` and associated sites, social pages, Workday Community, and the Workday APIs. A customer career site on `myworkdayjobs.com` is run by the customer on Workday's platform. The page does not say that it covers these sites. I could not find a terms page that covers them. The customer's own terms may apply.
- Section 2 prohibits: "Use any data mining, robots or similar data gathering or extraction methods" designed to scrape or extract data from the Sites; "Develop or use any applications that interact with our Sites without our prior written consent"; and "Bypass or ignore instructions contained in our robots.txt file".
- Section 4: "you may not use any Workday APIs without authorization under a separate agreement with Workday". The `/wday/cxs/` endpoint is not a published Workday API, so it is unclear if this applies.
- The terms vary by region and date. Other locale pages have different wording.

Risk notes for this project (one user, personal use, low volume):

- Reading a public job list at a low rate, and obeying each tenant's robots.txt, is the lowest-risk way.
- Bypassing the captcha or the throttle would conflict with the "circumvent measures" clause if it applied. Do not do it.
- The terms do not give a clear yes or no. The project owner must decide.

## Official APIs

Status: **not read**.

Workday has official web services and REST APIs. The docs are in Workday Community, and the Terms say Workday APIs need a separate agreement. I did not find a public Workday API for reading another company's job postings. I could not open the docs, so I make no claim about what they contain.

## Shape compared with the other three ATSes

I did not re-check Greenhouse, Lever and Ashby in this run. Issue #10 covers their shapes. The table describes Workday only. Confirm the comparison against #10.

| Point | Workday |
| --- | --- |
| Board key | Three values: tenant, `wdN` host and site name. All come from a career-site URL. |
| List call | `POST` with a JSON body. List items are thin: title, path, location text, relative date, requisition ID. |
| Detail call | A second request for each job is needed for the description. This multiplies requests, and the throttle makes that costly. |
| Dates | Relative text ("Posted 14 Days Ago"), not a timestamp. Compute an approximate date, or take it from the detail. |
| Locations | A text summary ("2 Locations") in the list. The full list needs the detail. |
| Job ID | The requisition ID in `bulletFields` and the `externalPath` suffix (for example `JR2018162`). Key it together with the tenant. |
| Filters | Opaque facet ids that differ for each tenant. Server-side filtering needs a first call to learn the ids. Filtering on the client avoids this. |
| Contract | No public documentation. |
| Rate limit | Strict, with a captcha page. |

## Recommendation for the design

- Treat Workday as a second-tier adapter: optional and best-effort.
- Keep the adapter behind the same normalized job interface as the other ATSes, but isolate the Workday specifics (two-step fetch, relative dates, per-tenant host).
- Fetch the list at a low rate, with a descriptive User-Agent, a long back-off on 429, and a check that the response is JSON. Store the last success per tenant.
- Use the sitemap to find new postings. Fetch a detail only for jobs not seen before. This keeps the request count low.
- Let the user add each tenant by pasting the career-site URL, and parse the tenant, host and site from it.

## Open items

- Confirm the detail response shape and the page-size limit with a slower, one-off test.
- Find the actual rate limit and the back-off time.
- Decide the terms-of-use risk. This is a decision for the project owner.
- Check how many of the target employers use Workday at all, to judge if the effort pays off.
