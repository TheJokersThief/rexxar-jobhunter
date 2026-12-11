# Rules

A **Rule** tests one thing about a Job. A **Rule Set** is a named group of Rules. It removes Jobs and gives each remaining Job a **Score**.

## Steps

1. Select **Rule Sets**, then **Create a Rule Set** or **New Rule Set**.
2. Enter a name.
3. Select **Add Rule**. Select the **Mode** and the **Type**, and fill the fields. The preview at the top shows how many Jobs match.
4. Select **Save**.

To change a Rule Set later, select it on the Rule Sets screen, or select **Edit rules** on All Jobs. Select **Set as default** to make it the one that the Inbox uses first.

## Reference

### Modes

| Mode      | Effect                                             |
| --------- | -------------------------------------------------- |
| `require` | Removes each Job that does not match.              |
| `exclude` | Removes each Job that matches.                     |
| `weight`  | Adds the weight to the Score of each matching Job. |

A weight is a whole number that is not 0. A negative weight lowers the Score.

### Common fields

- **Rule name** (optional): a name for you. "Why this Score" shows it. It changes no match.
- **include unknown**: some Jobs do not have the data that a Rule needs. Then the result is "unknown". With this option, the Rule treats unknown as a match: `require` keeps the Job, `exclude` removes it, and `weight` adds the weight. Without the option, unknown is not a match.

### Types

#### age

Matches a Job that is not older than **Maximum age in days** (1 to 36500). The age starts at the date that the job board gives for the Job. If the board gives none, it starts when the server first saw the Job.

#### location

Matches if one of these is true:

- **Countries**: the country of the Job is equal to one of the lines.
- **Cities**: the city of the Job is equal to one of the lines.
- **Location text contains**: the location, as the board wrote it, contains one of the lines.
- **allow remote**: the Job is remote. Its other locations do not matter.

Case does not matter. The result is unknown if nothing matches and a missing value could have matched: the Job has no location, it has no country or city for a list that you filled, or you allow remote and its work mode is unknown.

Many job boards give no separate country or city. For that reason, **Location text contains** is the most reliable list.

#### title

Matches a title that contains one of the **Title words**. With **match titles that do not contain them**, it matches a title that contains none. Case does not matter. The words match parts of words: `intern` also matches `Internal`. A Job without a title is unknown.

#### salary

Without a minimum, it matches a Job that lists a salary.

With a **Minimum yearly salary** and a three-letter **Currency**:

- If the highest listed salary reaches the minimum, the Job matches. If it does not, the Job does not match.
- If only a lowest salary is listed and it reaches the minimum, the Job matches. If it does not, the result is unknown.
- The result is also unknown if the Job lists no salary, uses another currency, or gives a salary that is not yearly. The server converts no currency and no period.

Many Jobs list no salary, so consider **include unknown**.

#### category

Matches a Job that has one of the values that you select.

| Category        | Values                                                      | Source                                   |
| --------------- | ----------------------------------------------------------- | ---------------------------------------- |
| work mode       | `onsite`, `hybrid`, `remote`                                | The job board, the posting text, or you. |
| maturity        | `startup`, `scale-up`, `established`, `old-school`          | You set it on the Companies screen.      |
| employment type | `full_time`, `part_time`, `contract`, `temporary`, `intern` | The job board.                           |

A Job without a value is unknown.

#### red flag

Matches a Job that has a Red Flag that you did not dismiss. Match by:

- **severity**: a flag of this severity or higher. The order is `info`, `warn`, `high`.
- **flag id**: one flag.

| Flag id               | Severity | Raised when the posting                          |
| --------------------- | -------- | ------------------------------------------------ |
| `competitive-salary`  | info     | calls the salary competitive but gives no range. |
| `unpaid-work`         | high     | asks for unpaid or commission-only work.         |
| `long-hours`          | high     | expects work outside normal hours.               |
| `work-hard-play-hard` | warn     | promotes a "work hard, play hard" culture.       |
| `family`              | warn     | describes the company as a family.               |
| `hype-title`          | info     | asks for a rockstar or a ninja.                  |
| `many-hats`           | info     | expects one person to do many roles.             |
| `unlimited-time-off`  | info     | offers unlimited time off.                       |

The flags of an [Assessment](assessment.md) have ids that start with `llm-`. Match them by severity.

#### similar to shortlisted

Needs [embeddings](configuration.md#turn-on-embeddings). Matches a Job whose text is at least this similar to one Job on your Shortlist. The value is more than 0 and at most 1. The editor starts with 0.85. With an empty Shortlist, no Job matches. A Job that the server has not embedded yet is unknown. With embeddings off, every Job is unknown.

### Limits

| Item                  | Limit     |
| --------------------- | --------- |
| Rules in a Rule Set   | 50        |
| Values in one list    | 100       |
| One value             | 200 bytes |
| Rule Set or Rule name | 100 bytes |

Rule Set names must be different. Case does not matter.

## Worked example

The Rule Set:

| #   | Mode    | Type     | Setting                              |
| --- | ------- | -------- | ------------------------------------ |
| 1   | require | title    | `backend`, `back-end`, `back end`    |
| 2   | require | location | text `London`, allow remote          |
| 3   | exclude | title    | `manager`                            |
| 4   | require | salary   | minimum 70000 `GBP`, include unknown |
| 5   | weight  | title    | `senior`, +10, name `Senior`         |
| 6   | weight  | age      | 14 days, +5                          |
| 7   | weight  | salary   | no minimum, +3                       |

The Jobs:

| Job | Title                       | Place          | Salary          | Age     | Result                |
| --- | --------------------------- | -------------- | --------------- | ------- | --------------------- |
| A   | Senior Backend Engineer     | London         | 80000-95000 GBP | 3 days  | Score 18 (10 + 5 + 3) |
| B   | Backend Engineer            | Remote         | none            | 2 days  | Score 5               |
| C   | Senior Back-end Engineer    | London         | none            | 30 days | Score 10              |
| D   | Backend Engineering Manager | London         | none            | 1 day   | Removed by Rule 3     |
| E   | Backend Developer           | Berlin, onsite | none            | 1 day   | Removed by Rule 2     |

The list shows A, then C, then B.

## How it works

The server applies the Rule Set each time that you look at a list. It does not store a Score, so a change of a Rule shows immediately.

1. A Job must match every `require` Rule and no `exclude` Rule.
2. The Score is the sum of the weights of the `weight` Rules that match. It starts at 0.
3. The highest Score is first. For equal Scores, the newest Job is first.

The Shortlist shows all its Jobs with their Scores, also the ones that a Rule would remove. On All Jobs, you can also sort by date or by title.

**New** Jobs: each Rule Set records when you last selected "I'm done for now". For your first Rule Set, all Jobs are New until you select it. For a Rule Set that you make later, this time starts when you make it. The Inbox shows the Jobs that the server first saw after that time.

Your own choice of a work mode wins over all other sources. Then comes the job board, then an Assessment that is at least 80% sure, then the words of the posting.

The default Rule Set cannot be deleted while other Rule Sets exist.
