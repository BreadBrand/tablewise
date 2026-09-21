# Ingredient identity experiment: how to clean matching names

Run 2026-09-21. Background: `docs/ingredient-identity.md` and
`docs/superpowers/specs/2026-09-11-ingredient-raw-text.md` (part A, the schema seam, is
done). This records the offline experiment for part B: how "garlic cloves, minced" should
become the name grocery matching uses. The experiment code is not in the repository (see
"Reproducing"); everything needed to redo it is here.

## The question

`ingredients.name` is whatever a recipe author typed, so prep text becomes identity:
"garlic cloves, minced", "…, roasted", "garlic, minced" are separate ingredients, and every
similar pair costs someone a "are these the same?" prompt. About 45% of the dev ingredient
names carry a comma clause. Which technique removes the noise without silently merging
things that are different?

## Method

- **Data (dev database, read-only):** 65 recipes, 353 ingredient lines, 264 distinct ingredient
  names (names ending in a test-run UUID excluded), and the 73 "same ingredient?" decisions one
  person recorded: 45 merge, 28 keep separate.
- **Answer key:** those 73 decisions, **with six mistakes corrected** (below). Scores are
  against the corrected key; the raw-record numbers are in the last column of the table.
- **Approaches** (each maps a name to the name grocery matching would use; two names that map
  to the same string count as merged):
  - *Status quo:* the name as typed.
  - *Rules:* cut at the first comma and drop parentheses; optionally strip ordinary prep words
    at either end; optionally singularize the last word.
  - *Statistical tagger:* `ingredient-parser-nlp` 2.7.0 (MIT, Python), a sequence-labelling
    model of the kind the New York Times' open-source ingredient tagger uses. Fed reconstructed
    lines ("2 tablespoon butter, melted") and the words it labels as the ingredient name
    kept. Optionally also its match to a USDA Foundation Foods entry (works offline), used
    always or only when its confidence is at least 90%.
  - *LLM as a name cleaner:* Claude Sonnet 5 asked to return the grocery name for each name
    (prompt in Appendix A).
  - *LLM as a pairwise judge:* Claude Sonnet 5 asked, for each recorded pair, "would one grocery
    purchase satisfy both lines?": same, different, or unsure (prompt in Appendix B).
- **Measures:** merges recovered (of the 45); keep-separate answers wrongly merged (of the 28);
  distinct names left (of 264); and "similar pairs left", the number of name pairs still similar
  enough (pg_trgm similarity above 0.4, the app's cutoff) to raise a question. That last one is a
  catalogue-wide proxy for prompts (the app only asks about pairs on the same list), so read it
  as a ratio.
- **LLM runs were blind:** each batch was a fresh `claude -p` process with tools turned off,
  run from a neutral directory, so it never saw the answer key. The judge saw only the two
  names of each pair, with the pair order and the order within each pair shuffled. The examples in
  the judge's instructions were checked against the ingredient catalogue so they could not leak
  the key.

## The six corrections to the key

The recorded decisions were made in bulk during QA. The judge disagreed with the record on six
pairs, the person who made the decisions reviewed them, and the judge was right each time:

| pair | recorded | corrected |
|---|---|---|
| ground beef + ground pork | merge | separate (different products) |
| ground ginger + ground pepper | merge | separate |
| large red bell pepper, sliced + large red onion, sliced | merge | separate |
| garlic cloves, minced + garlic cloves, roasted | separate | merge (only preparation differs) |
| garlic cloves, roasted + garlic cloves, sliced | separate | merge |
| large eggs + large eggs, beaten | separate | merge |

The same six were corrected in the dev database. **This is partly circular for the judge's
score:** the corrections came from reviewing the judge's own disagreements, so only its other
55 agreements are independent evidence. Pairs where the judge and the record already agreed were
not re-reviewed, and the 12 "unsure" pairs were not adjudicated.

## Results

| approach | merges recovered | wrongly merged | distinct names | similar pairs left (162 now) | raw record: merges / wrongly merged |
|---|---|---|---|---|---|
| status quo | 0/45 | 0/28 | 262 | 162 | 0 / 0 |
| rules: cut at first comma | 21/45 | 0/28 | 221 | 102 | 18 / 3 |
| rules + strip prep words | 21/45 | 0/28 | 221 | 115 | 18 / 3 |
| rules + singularize | 26/45 | 0/28 | 215 | 102 | 23 / 3 |
| tagger name | 32/45 | 0/28 | 207 | 95 | 29 / 3 |
| tagger name + singularize | 32/45 | 0/28 | 202 | 88 | 29 / 3 |
| tagger + USDA match, always | 39/45 | 1/28 | 179 | 47 | 36 / 4 |
| tagger + USDA match, if confidence ≥ 90% | 39/45 | 0/28 | 183 | 55 | 36 / 3 |
| LLM as a name cleaner | 31/45 | 0/28 | 200 | 83 | 28 / 3 |

**Pairwise judge** (73 pairs): settled **61** (same or different), left **12** for a person as
"unsure". Against the corrected key it had no disagreements (see the circularity note above);
against the raw record it agreed on 55 of 61. By corrected answer: of 45 merges it said same 37,
different 0, unsure 8; of 28 keep-separate it said same 0, different 24, unsure 4. On the 21
prep-clause pairs it said same 21 times.

The 12 it handed back (the reason is the judge's own):

| pair | corrected answer | why unsure |
|---|---|---|
| chicken breasts / boneless, skinless chicken breasts | separate | plain may mean bone-in |
| butter or oil / butter | merge | line offers alternatives |
| red or yellow onion, sliced / large red onion, sliced | merge | line offers alternatives |
| olive oil, divided, as needed / extra virgin olive oil, as needed | merge | olive oil vs extra virgin; often swapped |
| salt / kosher salt | merge | table vs kosher salt; often swapped |
| Rice Chex cereal / cereal | separate | generic cereal vs specific brand |
| large onion, finely diced / large red onion, sliced | separate | unspecified onion vs red onion |
| no-sodium chicken stock / chicken stock | merge | no-sodium is a separate product |
| chicken stock / low-sodium chicken stock | merge | separate product but often swapped |
| large red bell peppers, sliced into 1/4-inch strips / large yellow bell pepper, sliced | separate | red vs yellow, sometimes interchangeable |
| fresh lime juice / lime juice | merge | fresh limes vs bottled juice may differ |
| mild Italian sausage with fennel / bulk mild Italian sausage | merge | fennel and bulk vs links may differ |

## What it shows

1. **Prep clauses are the easy part.** Cutting the name at the first comma recovers all 21
   prep-clause merges with no model at all, and the judge said "same" on all 21. Nothing more
   sophisticated is needed for them.
2. **What is left is variety and synonym merging** ("kosher salt" / "salt", "white sugar" /
   "sugar", "lime juice" / "fresh lime juice", the chicken stock variants). Stripping words cannot
   do those. It takes knowledge of which foods are interchangeable.
3. **The tagger plus USDA matching reached 39/45 with no wrong merges**, and its 6 remaining errors
   are all missed variety merges (so a person is still asked; it fails safe). But it is a Python
   dependency, its USDA matches are sometimes confidently wrong ("white sugar" matched to
   confectioner's sugar at confidence 1.00; "Parmigiano-Reggiano" to Romano at 0.50; "chicken
   cutlets" to veal at 0.60, "sushi rice" to wild rice at 0.70), and USDA names are nutrition names
   ("Salt, table, iodized"). A 90% confidence cut removes the low-confidence errors, not the
   confident one.
4. **An LLM asked to clean names adds little** over the plain tagger (31 vs 32). With the prompt used
   it behaved like a careful name-cleaner and did not attempt the variety merges. It measured the
   prompt as much as the model.
5. **An LLM asked to judge pairs does the variety job and knows when to stop.** It settled 61 of 73,
   and its 12 hand-backs are largely the pairs a person should decide (alternatives, kosher vs table
   salt, low-sodium stock). Unlike every name-based approach it reports uncertainty.
6. **Practical notes:** the tagger needs ordinary unit words (the app's tablespoon unit is named
   `tbls`, which it read as part of the ingredient name); it downloads a small NLTK model on first use;
   it reads "butter or margarine" as two names, which is useful. A naive comma cut misfires on names
   where a comma is part of the name ("boneless, skinless chicken breasts" becomes "boneless"), so a
   rule needs a guard or the judge as a backstop. Plurals need their own step ("eggs" stays "eggs").

## Decision (2026-09-21)

**Direction: simple rules for prep clauses, plus an LLM pairwise judge on the pairs that remain, with a
person only on "unsure". No Python service.**

- Rules (cut at the first comma, drop parentheses, with a guard for commas inside names) handle the
  easy 21 in Go, offline and deterministically.
- The judge handles the flagged remainder, cached per pair so each pair is judged once, with "same"
  and "different" applied and "unsure" going to a person exactly as prompts work today. If the
  service is unavailable, the fallback is today's behavior: ask the person.
- **Why not a Python service:** it is a second runtime to deploy and keep alive next to a single Go
  binary, plus model and data downloads, for a gain (the variety merges) that the judge covers
  anyway. It ran quickly (all 264 names in a minute or two on the dev machine; not timed precisely), so
  speed is not the objection; operational weight is.
- **Why not a hosted third-party parsing service:** not evaluated. It would add a vendor, a cost and
  data leaving the app, and a parser still would not settle "kosher salt" versus "salt".
- **What it costs:** an Anthropic API key with its own billing (a Claude subscription is for the user's
  own Claude Code use and cannot power a deployed app). The experiment ran 2 judge calls for 73 pairs,
  about $0.08 at API rates including Claude Code's own overhead, so a direct API call should be
  cheaper; not measured.

## Guardrails the design must have

- The failure to prevent is a **wrong "same"**, which silently hides an ingredient someone would
  forget to buy. None occurred in the sample, but the app must show what was merged automatically
  and let a person undo it.
- Never auto-merge lines that offer alternatives ("butter or oil"); the judge already returns those
  as unsure.
- Record who decided (a person or the model) and the model and prompt version, so verdicts can be
  audited and re-run. Pin the model; expect answers to vary run to run.
- A person's decision always overrides the model's.
- Re-check on a fresh sample after a few weeks of real use; this evidence is 73 pairs from one
  household.

## Prerequisites and open questions

- **Return each recipe line's `ingredientId` and have the edit form send it back for unedited
  lines** (spec: "Prerequisite for the normalization follow-up"). Without it, editing a recipe
  recreates the noisy ingredient from its text.
- Get an API key and decide where it lives on the server.
- Decide where and when the judge runs (at list generation for the pairs flagged on that list is the
  natural place) and how the list behaves while waiting.
- Decide how verdicts are stored. This overlaps the backlog item "household-level merge decisions":
  store them per household from the start rather than per user.
- Define the rule guard for commas inside names.

## Limitations

Small sample (73 pairs, one household, one model); the key is one person's clicks, corrected only
where the judge disagreed; run-to-run variance of the LLM was not measured; USDA mismatches on names
outside the decision pairs are visible only by inspection; and the cost was measured through Claude
Code, not the API.

## Reproducing

The experiment was a small Python project (a read-only export, a reimplementation of pg_trgm's
`similarity()` checked against Postgres, the approaches above, a scorer, and the two LLM prompts),
kept on the author's machine and deliberately not committed. To redo it: export the lines and
decisions from the database, apply the six corrections, run each approach, and score merges recovered
and keep-separates wrongly merged. LLM calls used `claude -p --tools "" --no-session-persistence
--output-format json` from a neutral directory (not `--bare`, which skips the keychain login).

## Appendix A: name-cleaner prompt

```
You normalise recipe ingredient names to the name of the item as it is sold in a grocery store.

Rules:
- Remove preparation words and clauses (minced, melted, divided, "cubed and divided", roasted, sifted, ...).
- Use the singular form.
- Keep genuinely different products different: buttermilk, peanut butter and butter are three different items.
- If a name offers alternatives ("butter or oil"), return it unchanged; it is a choice, not a spelling variation.
- Do not invent ingredients and do not drop meaningful words ("all-purpose flour" stays "all-purpose flour").

Return ONLY a JSON object mapping each input string, spelled exactly as given, to its grocery name.

Inputs:
<JSON list of up to 40 names>
```

## Appendix B: pairwise-judge prompt

```
You help decide whether two ingredient lines from recipes should become ONE line on a shared grocery list.

For each pair, ask: would buying a single item at the grocery store satisfy both lines?
Differences in preparation, cut, size or the words around the ingredient (chopped, melted,
divided, "plus more for serving", "as needed") do not matter. Differences in what you
actually buy do.

Give one verdict per pair:
- "same": one purchase satisfies both.
- "different": you would buy two different things.
- "unsure": it depends, or a person should decide (for example a variety that is only
  sometimes interchangeable, or a line that offers alternatives).

How to think (these are not among the pairs below):
- "mozzarella, shredded" and "mozzarella" -> same (only the preparation differs)
- "rice" and "rice vinegar" -> different (two different products)
- "green onions" and "scallions" -> same (two names for one item)
- "coconut oil" and "coconut" -> different (two different products)
- "breadcrumbs" and "panko" -> unsure (often swapped, but two products; a person should decide)

Return ONLY a JSON array with one object per pair, in this form:
{"id": <number>, "verdict": "same" | "different" | "unsure", "reason": "<a few words>"}

Pairs:
<one JSON object per line: {"id": n, "a": "...", "b": "..."}>
```
