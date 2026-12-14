---
name: researching-options-before-building
description: Use when the user doesn't yet know what to build — "look into", "what's the best way to", "compare X and Y", "is this worth doing" — and needs researched options, a decision record and a design before any spec or contract.
---

# Researching options before building

## When to use

Use when the outcome is not yet nameable, or when it is nameable but the approach is open — a new integration, vendor, auth model or UX. The request sounds like "look into", "find the best way", "what exists", "compare X and Y", "is this worth doing", or the user says they don't know what they want.

Do not use it when the outcome is nameable and the approach is settled by the repository's existing pattern. Go straight to `planning-a-feature-with-the-loop-kit`.

Assumes web search and page crawl, plus shell access to the repository. The loop's command mechanics live in `setting-up-feature-tasks-with-an-evaluator`; this skill does not repeat them.

## The one rule

Exploration diverges; delivery converges. Never mix them.

- In Explore there is no contract, no dispatch and no attempt budget. Breadth is the point.
- Every round must narrow. If a round ends with more open questions than it started, the question was too broad. Split it.
- A round is finished when the decision can be stated in the past tense: "We chose X over Y because Z, and we accept costs A and B."

## Move 0 — Sharpen the decision

Do not search yet. Write a decision brief, one screen:

```
Decision: whether to <build / adopt / change> <thing> for <who>,
          judged on <criterion 1>, <criterion 2>, <criterion 3>.
Constraints that change the answer: <stack, team, hosting, budget, timeline, maintenance>.
Not deciding: <adjacent questions>.
Timebox: <20 sources or 45 minutes>.
Output: 3 candidates, a recommendation, what I could not verify.
```

Send it as a message, not a document, and ask one thing: "is this the right question?" A wrong question wastes the whole sweep.

If the user cannot supply the constraints, propose defaults and mark them: "self-hosted, one service, SQLite, no new vendor."

## Move 1 — Survey

**Vocabulary ladder.** Search three rungs, in order:

| Rung | Query | Returns |
|---|---|---|
| 1 | the user's words: "save links to read later" | listicles, SEO |
| 2 | the field's term: "read-it-later", "link rot", "full-text extraction" | projects, comparisons |
| 3 | the implementation term: "readability.js", "SQLite FTS5", "single-file archive" | trade-offs, limits |

If every result is a listicle, you are on rung 1. Climb.

**Source hierarchy.**

| Rank | Source | Use for |
|---|---|---|
| 1 | docs, source, changelog, RFC, issue tracker | facts, limits, maintenance |
| 2 | maintainer writeups, postmortems, benchmarks with a stated method | why, and what broke |
| 3 | forum threads | failure modes, never facts |
| 4 | listicles | discovering names only |

Date and version every claim. "Maintained" means a release in the last twelve months and a healthy open-issue ratio, not a confident README.

**Candidate portfolio.** Generate four, not one:

- keep the workaround / do nothing;
- adopt an existing tool;
- build the boring version;
- build the ambitious version.

At least one must be "don't build this". If all four are variants of your first idea, you have not diverged.

**Timebox.** Twenty sources or forty-five minutes, whichever comes first. Stop when the next source, if it agreed with you, would not change the decision.

## Move 2 — Evaluate

1. Write the **kill criteria** first: "out if it needs a second service", "out if no release in two years", "out if it cannot run on the box". Apply them before scoring, or you will score your way to a favourite.
2. Choose three to five **criteria from the user's constraints**, not generic ones. Fit with the stack, operational burden, maturity, learning curve, performance at expected scale, cost, lock-in, security.
3. Fill a table where every cell is a number, a quote, or **unknown**. No adjectives.

```
| Criterion      | A           | B                | C          |
|----------------|-------------|------------------|------------|
| runs on 1 box  | yes         | yes              | no         |
| search quality | unknown     | FTS5, good       | managed    |
| ops burden     | 1 container | 1 container + PG | vendor     |
| exit path      | export .md  | API only         | none       |
```

4. Add the **operational cost** row: who upgrades it, what pages at 2 a.m., what happens when the vendor disappears.
5. Name the strongest argument against your recommendation. If you cannot, you have not evaluated.

## Move 3 — Decide

Write the decision record before presenting options. One decision per record.

```
# 004 — Adopt Karakeep instead of building a reader
Status: proposed | accepted | superseded
Date: 2026-12-07

## Context
What we need, the constraints, what we are optimizing for, what we are not.

## Decision
We will <do X>, because <reason>.

## Consequences
Easier: ...
Harder: ...
We give up: ...

## Alternatives
- Wallabag — rejected because ...
- Build on SQLite FTS — rejected because ...
- Keep browser bookmarks — rejected because ...

## Revisit if
<the event or evidence that would reopen this>
```

Then send **three options and a recommendation**, not a report:

> "A: adopt Karakeep — working this week, search is theirs. B: build capture on SQLite FTS — two features, search is yours, mobile is rough. C: full offline reader — four features, highest cost. I recommend B if search is the point; A if you want it this week. Which loss hurts less: owning search, or waiting?"

Rules for the options message:

- Three options, one recommendation, one trade-off question.
- Ask about the past, not the future: "what did you do last time you needed this?" beats "would you use X?".
- Ask "what would make you reject this?" to surface the boundary.
- Show a concrete artifact — a flow, a mock, a sample output — when the choice is about experience rather than technology.
- Ask in outcomes; decide in technology. Never ask the user to choose a library.
- Every round carries a default: "I'll assume A unless you say otherwise."

## Move 4 — Design

The decision record is *why*. The design is *what it is like*. One screen:

```
## Flow
1. ...
2. ...

## States
Empty: ...
Loading: ...
Error: ...
Success: ...

## Data
What is stored, where, for how long.

## Permissions
Who can see and do what.

## Failure modes
What happens when the network, the database or the third party fails.

## Slices
S1: <thinnest path through every layer>
S2: ...
```

Rules:

- Every step has a nameable behaviour. "User opens the page" is not a step; "user sees the last 20 items, newest first" is.
- Decisions that are expensive to reverse — data model, auth, public API, vendor — are named as decisions, not buried in the flow.
- Iterate until the user can point at it and say "that's it". Each round, record what changed and why.
- The first slice is the walking skeleton: one real path through UI, API, data and deploy. Not "set up the project".

## Move 5 — Hand off

1. Write `.loop/spec.md`: outcome, users, constraints, non-goals, assumptions, open questions.
2. Write `.loop/design/<slug>.md` and `.loop/decisions/NNN-<slug>.md`. Commit both.
3. Derive the feature list from the design slices, in dependency order.
4. Switch to `planning-a-feature-with-the-loop-kit` for the contract and dispatch.

Do not put research items in `features.json`. The ledger is for verified delivery; a research item has no acceptance criteria and would poison the attempt budget.

## Worked example

Request: "I want a self-hosted place to save links and search them later."

Brief: whether to build or adopt, judged on search quality, phone capture and ops burden; constraints: one box, SQLite, no paid services.

Portfolio: keep bookmarks; adopt Karakeep; build capture + FTS5; build a full offline reader.

Evaluation kills the offline reader (needs mobile clients) and bookmarks (no full text). Karakeep wins on time-to-value; building wins on search ownership.

Message: "A working this week; B two features and search is yours; C four features. I recommend B if search is the point." The user picks B.

Design: import → extract → index → search page → save from phone. S1 is "save a URL from the CLI and find it by a word in the body". Then the S1 contract.

## Gotchas

- A decision record with no "revisit if" becomes dogma.
- A comparison table with no unknown cells is marketing.
- Three options that share a database, a language and a deploy target are one option.
- Research that never reaches a decision is procrastination with citations.
- The user's stated preference is data, not a verdict. If the evidence contradicts it, say so once, record the trade-off, and proceed.
- A spike is throwaway: branch, timebox, no contract, no evaluator, no merge. If it must be kept, it enters the loop as a feature from base.
