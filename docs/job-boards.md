# Job boards

The server reads the job boards of Greenhouse, Ashby, Lever, Personio, Workable, SmartRecruiters and Teamtailor.

## Steps

### Add a Company

1. Select **Companies**.
2. Paste the address of the job board into **Job board URL**. Or select **Enter the ATS and slug by hand**.
3. Select **Preview**. The server reads the board and shows what it found.
4. Select **Confirm and add**.

### Poll a Company now

The server polls each Company at intervals. To read the job boards before the next Poll:

1. Select **Companies**.
2. Select **Poll now** in the row of an enabled Company, or **Poll all now** for all enabled Companies.

The screen tells you how many Polls it queued. A Poll that is already due or running is not queued again. A Poll that waits for a later time runs now. **Poll all now** starts the Polls over 3 minutes. The **Poll status** column shows each result.

An [AI client](operations.md#connect-an-ai-client-mcp) can do the same with the `poll_company` and `poll_all_companies` tools.

### Stop following a Company

On the Companies screen, clear **Enabled**. The server keeps its history and does not read the board.

## Reference

An address must start with `https://`.

| ATS             | Address                                                                                  | Slug                      |
| --------------- | ---------------------------------------------------------------------------------------- | ------------------------- |
| Greenhouse      | `https://boards.greenhouse.io/<slug>`                                                    | `<slug>`                  |
| Lever           | `https://jobs.lever.co/<slug>` (also `jobs.eu.lever.co`)                                 | `<slug>`                  |
| Ashby           | `https://jobs.ashbyhq.com/<slug>`                                                        | `<slug>`                  |
| Personio        | `https://<slug>.jobs.personio.de` or `https://<slug>.jobs.personio.com`                  | `<slug>`                  |
| Workable        | `https://apply.workable.com/<slug>`                                                      | `<slug>`                  |
| SmartRecruiters | `https://jobs.smartrecruiters.com/<slug>`                                                | `<slug>`                  |
| Teamtailor      | `https://<name>.teamtailor.com`, or on its own domain `https://careers.example.com/jobs` | The host name of the site |

For Teamtailor on an own domain, the address must be the job list (`/jobs`) or one job.

### Starting Companies

A server that has no Companies adds a list of approximately 260 Companies when it starts, so that you have Jobs to see. The list is in [`seed.txt`](../backend/internal/companyapi/seed.txt), and each release contains it. Disable the Companies that you do not want.

If the server has one Company or more, also a disabled one, it does not add the list. To turn the list off, start the server with `-seed-companies=false` or `REXXAR_SEED_COMPANIES=false`.

## How it works

The server queues the first Polls over the first 10 minutes. The server sends one request at a time to each job board host (see `-per-host-limit` in [Configuration](configuration.md)). Greenhouse and SmartRecruiters need one request for each Job, so the Jobs of those Companies take longer to be complete.

### Workable and SmartRecruiters

Workable limits requests strictly, so the server sends at most one request in 5 seconds to it. For SmartRecruiters, the server sends at most two requests in a second.

SmartRecruiters does not say if a name is unknown, so you can add its board only while the board has one Job or more.

The server reads the description of a SmartRecruiters Job only when the Job is new or its entry in the list changed. A change of the description alone does not show. These two systems give no salary that the server reads.

### Teamtailor

The server reads the public RSS feed of the site, `/jobs.rss`, and needs no key. Because you choose the host, the server connects only with HTTPS and only to public addresses, also after a redirect. It does not use a proxy for these sites.

If the list changes while the server reads its pages, the Poll fails and closes no Job. The feed gives no salary and no employment type. It gives a Work Mode only for remote and hybrid Jobs.

### Personio

The server reads the public XML feed on the `.de` domain. It asks for the English text. If a posting has no English text, the server takes the posting in the default language of the Company. If that text is also empty, the Job has no description.

The feed does not give a Work Mode, so only the words of the posting give one. The server reads a salary only when it is yearly.
