// Grocery-list merge math (cross-type density conversion, same-type base-unit
// summing) routinely produces float noise like 430.19399999999996 or
// 1.9999999999999998 -- round for display only; the underlying stored/summed
// value is untouched.
function roundQuantity(quantity: number): number {
  return Math.round(quantity * 100) / 100
}

// Renders a recipe_ingredients line for display. "piece" is a count unit,
// not a real unit of measure, so "6 piece large eggs" doesn't read as
// English -- it's dropped entirely ("6 large eggs"). Real units pluralize
// at quantities other than 1 ("5 tablespoons butter", not "5 tablespoon
// butter"); all of this app's units (see backend/migrations) pluralize with
// a plain "s", so no irregular-plural table is needed.
export function formatIngredientLine(quantity: number, unit: string, name: string): string {
  const rounded = roundQuantity(quantity)

  if (unit.toLowerCase() === 'piece') {
    return `${rounded} ${name}`
  }

  const unitLabel = rounded === 1 ? unit : `${unit}s`
  return `${rounded} ${unitLabel} ${name}`
}
