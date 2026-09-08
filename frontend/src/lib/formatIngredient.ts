// Renders a recipe_ingredients line for display. "piece" is a count unit,
// not a real unit of measure, so "6 piece large eggs" doesn't read as
// English -- it's dropped entirely ("6 large eggs"). Real units pluralize
// at quantities other than 1 ("5 tablespoons butter", not "5 tablespoon
// butter"); all of this app's units (see backend/migrations) pluralize with
// a plain "s", so no irregular-plural table is needed.
export function formatIngredientLine(quantity: number, unit: string, name: string): string {
  if (unit.toLowerCase() === 'piece') {
    return `${quantity} ${name}`
  }

  const unitLabel = quantity === 1 ? unit : `${unit}s`
  return `${quantity} ${unitLabel} ${name}`
}
