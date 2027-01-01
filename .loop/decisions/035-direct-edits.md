# 035 — Direct edits: the non-behavioural class, never a size judgement

Status: accepted (user, 2027-01-01)
Date: 2027-01-01
Relates to: 034 (goal above contract), `.loop/direct-edits.md`, repo-notes § "Direct edits (no loop)"

## Context

The kit barred the planner from writing implementation code and defined no other landing path, so a
README refresh took a full implementer → evaluator cycle (F-107, d10f4bf77b) while the README had
gone stale after F-106. At the same time the smallest behaviour change — F-108, a one-word sidebar
label (9564547575) — was rightly looped: the evaluator built, ran and pixel-diffed the shell and
confirmed the reference from LobeHub source.

The user is on the fence about a judgement-based "one-line" allowance; the worry is that a "small
enough" judgement is the same judgement that decomposes a feature into quick edits.

## Decision

A planner may make **direct edits** — commits on the branch without a contract, an implementer or
an evaluator — only in the project's declared **non-behavioural class**:

- documentation of the current state (README, docs, notes describing what the code already does);
- comments;
- generated output (run the generator the change's input requires);
- the loop's own records (`.loop/`).

Never direct, however small: anything that changes what a user sees, gets or can do — UI, copy
shown in the product, behaviour, data, shipped config, dependencies, behaviour tests.

Rules:

- size is not a boundary; the planner never judges a behaviour change "small enough";
- **no decomposition**: several quick edits that together change behaviour are one feature (or one
  slice in a neighbour), never N direct edits; direct edits planned beside a feature are a signal
  to fold them in;
- **every direct edit is recorded** — sha and one line each — in `.loop/direct-edits.md` in the
  same turn, and named in the reply;
- a doc never substitutes for a fix: editing the doc to match reality records it; changing the
  product is a feature.

The kit carries the generic rule (planner prompt + planning skill); this repo carries its
direct-edit class (repo-notes) and the log (`.loop/direct-edits.md`).
