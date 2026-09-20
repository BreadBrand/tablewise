// Grocery-list merge math (cross-type density conversion, same-type base-unit
// summing) routinely produces float noise like 430.19399999999996 or
// 1.9999999999999998 -- round for display only; the underlying stored/summed
// value is untouched.
function roundQuantity(quantity: number): number {
  return Math.round(quantity * 100) / 100
}

// Count units that are not a real unit of measure: "6 piece large eggs" and
// "3 each chicken breasts" don't read as English, so the unit is dropped
// entirely ("6 large eggs").
const UNITLESS_COUNT_UNITS = new Set(['piece', 'each'])

// Plural of a unit name. Unit names are not all plain words: the tablespoon unit
// is named "tbls" (an abbreviation, kept short on purpose) and new units are
// created from whatever a recipe author types ("pinch", "cloves", ...). So
// this is a small suffix rule, not "add an s":
//   - already ends in "s" ("tbls", "cloves", "lbs"): leave it. Unit names are
//     far more often already plural or an abbreviation than a singular word
//     ending in "s"; the cost is "glass" staying "glass".
//   - ends in x, z, ch or sh ("pinch", "dash", "box"): add "es".
//   - otherwise add "s". A multi-word name ("fluid ounce") only changes at the
//     end, which is where the plural belongs.
function pluralizeUnit(unit: string): string {
  if (/s$/i.test(unit)) return unit
  if (/(x|z|ch|sh)$/i.test(unit)) return `${unit}es`
  return `${unit}s`
}

// Renders a recipe_ingredients line for display. Real units pluralize at
// quantities other than 1 ("5 tablespoons butter", not "5 tablespoon butter").
export function formatIngredientLine(quantity: number, unit: string, name: string): string {
  const rounded = roundQuantity(quantity)

  if (UNITLESS_COUNT_UNITS.has(unit.toLowerCase())) {
    return `${rounded} ${name}`
  }

  const unitLabel = rounded === 1 ? unit : pluralizeUnit(unit)
  return `${rounded} ${unitLabel} ${name}`
}
