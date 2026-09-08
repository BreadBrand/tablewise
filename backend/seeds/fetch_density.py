#!/usr/bin/env python3
"""Look up ingredient densities from USDA FoodData Central and append them
to ingredient_densities.csv.

Workflow for adding a new ingredient as you write recipes:

    ./fetch_density.py search "black beans, canned"
        -> lists candidate foods with their fdcId

    ./fetch_density.py portions 175188
        -> lists that food's household measures (e.g. "1 cup" -> 240g)

    ./fetch_density.py add --fdc-id 175188 --name "black beans" \\
        --portion "1 cup" --note canned
        -> computes g/mL from that portion and appends a row to the CSV

Only add ingredients that plausibly appear in a recipe as EITHER a volume
measure (cups) OR a weight measure (grams/oz) across different recipes --
that's the only case ingredient_densities.grams_per_milliliter is ever used
for (see docs/db-schema.md). Proteins, garlic cloves, canned-good "1 can"
measures, and broth don't need a row here.
"""
import argparse
import csv
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
CSV_PATH = os.path.join(SCRIPT_DIR, "ingredient_densities.csv")
ENV_PATH = os.path.join(SCRIPT_DIR, "..", "..", ".env")
ML_PER_CUP = 236.588
ML_PER_TABLESPOON = 14.7868
ML_PER_TEASPOON = 4.92892
CSV_FIELDS = [
    "ingredient_name",
    "reference_amount",
    "reference_grams",
    "prep_note",
    "grams_per_milliliter",
    "source",
]


def load_api_key(explicit):
    if explicit:
        return explicit
    if os.environ.get("FDC_API_KEY"):
        return os.environ["FDC_API_KEY"]
    if os.path.exists(ENV_PATH):
        with open(ENV_PATH) as f:
            for line in f:
                line = line.strip()
                if line.startswith("FDC_API_KEY="):
                    return line.split("=", 1)[1].strip()
    sys.exit(
        "No FDC_API_KEY found. Set it in .env, export it, or pass --api-key.\n"
        "Get a free key at https://fdc.nal.usda.gov/api-key-signup"
    )


def api_get(path, api_key, **params):
    params["api_key"] = api_key
    url = f"https://api.nal.usda.gov/fdc/v1/{path}?{urllib.parse.urlencode(params)}"
    try:
        with urllib.request.urlopen(url) as r:
            return json.load(r)
    except urllib.error.HTTPError as e:
        if e.code == 429:
            sys.exit("USDA API rate limit hit — wait a bit and retry.")
        sys.exit(f"USDA API request failed ({e.code}): {e.reason}")


def cmd_search(args):
    api_key = load_api_key(args.api_key)
    params = {"query": args.query, "pageSize": args.limit}
    if args.data_type:
        params["dataType"] = args.data_type
    res = api_get("foods/search", api_key, **params)
    foods = res.get("foods", [])
    if not foods:
        print("No results.")
        return
    for f in foods:
        print(f"  fdcId={f['fdcId']:<10} [{f['dataType']}] {f['description']}")
    print(
        "\nSR Legacy entries tend to have the richest household-measure list "
        "(cups, tbsp, etc.) -- prefer those over Foundation/Survey when several "
        "options look equivalent. Next: ./fetch_density.py portions <fdcId>"
    )


def cmd_portions(args):
    api_key = load_api_key(args.api_key)
    d = api_get(f"food/{args.fdc_id}", api_key)
    print(f"{d.get('description')} (fdcId={args.fdc_id}, dataType={d.get('dataType')})")
    portions = d.get("foodPortions", [])
    if not portions:
        print("  (no household measures available for this food -- try a different fdcId)")
        return
    for p in portions:
        modifier = p.get("modifier") or p.get("measureUnit", {}).get("name", "?")
        print(f"  {p.get('amount')} {modifier} -> {p.get('gramWeight')} g")
    print(
        '\nNext: ./fetch_density.py add --fdc-id {} --name "..." --portion "<amount modifier text>"'.format(
            args.fdc_id
        )
    )


def portion_to_ml(amount, modifier):
    modifier = modifier.lower()
    if "cup" in modifier:
        return amount * ML_PER_CUP
    if "tablespoon" in modifier or modifier.strip() == "tbsp" or "tbsp" in modifier:
        return amount * ML_PER_TABLESPOON
    if "teaspoon" in modifier or "tsp" in modifier:
        return amount * ML_PER_TEASPOON
    return None


def cmd_add(args):
    api_key = load_api_key(args.api_key)
    d = api_get(f"food/{args.fdc_id}", api_key)
    portions = d.get("foodPortions", [])

    match = None
    for p in portions:
        modifier = p.get("modifier") or p.get("measureUnit", {}).get("name", "")
        label = f"{p.get('amount')} {modifier}".strip()
        if args.portion.strip().lower() in label.lower():
            match = p
            break
    if match is None:
        sys.exit(
            f"No portion matching {args.portion!r} found for fdcId {args.fdc_id}. "
            f"Run: ./fetch_density.py portions {args.fdc_id}"
        )

    amount = match["amount"]
    modifier = match.get("modifier") or match.get("measureUnit", {}).get("name", "")
    grams = match["gramWeight"]
    ml = portion_to_ml(amount, modifier)
    if ml is None:
        sys.exit(
            f"Portion {amount} {modifier!r} isn't a cup/tablespoon/teaspoon measure "
            "-- can't convert to a volume-based density from this portion. "
            "Pick a different one with `portions`."
        )

    density = round(grams / ml, 4)

    if os.path.exists(CSV_PATH):
        with open(CSV_PATH) as f:
            existing = list(csv.DictReader(f))
    else:
        existing = []

    for row in existing:
        if row["ingredient_name"].strip().lower() == args.name.strip().lower():
            print(
                f"'{args.name}' is already in the CSV "
                f"(grams_per_milliliter={row['grams_per_milliliter']}). "
                "Edit the file directly if you want to change it -- not appending a duplicate."
            )
            return

    is_new_file = not os.path.exists(CSV_PATH)
    with open(CSV_PATH, "a", newline="") as f:
        writer = csv.writer(f)
        if is_new_file:
            writer.writerow(CSV_FIELDS)
        writer.writerow(
            [
                args.name,
                f"{amount:g} {modifier}",
                f"{grams:g}",
                args.note or "-",
                f"{density:.4f}",
                f"USDA FoodData Central (fdcId {args.fdc_id})",
            ]
        )

    print(f"Added: {args.name} -> {density:.4f} g/mL (from {amount:g} {modifier} = {grams:g}g)")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--api-key", help="override FDC_API_KEY from .env/environment")
    sub = parser.add_subparsers(dest="command", required=True)

    p_search = sub.add_parser("search", help="search USDA FoodData Central for a food")
    p_search.add_argument("query")
    p_search.add_argument("--limit", type=int, default=8)
    p_search.add_argument("--data-type", choices=["Foundation", "SR Legacy", "Survey (FNDDS)", "Branded"])
    p_search.set_defaults(func=cmd_search)

    p_portions = sub.add_parser("portions", help="list a food's household measures (cup, tbsp, etc.)")
    p_portions.add_argument("fdc_id", type=int)
    p_portions.set_defaults(func=cmd_portions)

    p_add = sub.add_parser("add", help="compute density from a chosen portion and append to the CSV")
    p_add.add_argument("--fdc-id", type=int, required=True)
    p_add.add_argument("--name", required=True, help="ingredient_name to store (should match how recipes will name it)")
    p_add.add_argument("--portion", required=True, help="substring matching one of the portions listed by `portions`, e.g. '1 cup'")
    p_add.add_argument("--note", help="prep_note, e.g. 'chopped, raw' (defaults to '-')")
    p_add.set_defaults(func=cmd_add)

    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
