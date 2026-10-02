function roundQuantity(quantity: number): number {
  return Math.round(quantity * 100) / 100
}

const UNITLESS_COUNT_UNITS = new Set(['piece', 'each'])

function pluralizeUnit(unit: string): string {
  if (/s$/i.test(unit)) return unit
  if (/(x|z|ch|sh)$/i.test(unit)) return `${unit}es`
  return `${unit}s`
}

export function formatIngredientLine(quantity: number, unit: string, name: string): string {
  const rounded = roundQuantity(quantity)

  if (UNITLESS_COUNT_UNITS.has(unit.toLowerCase())) {
    return `${rounded} ${name}`
  }

  const unitLabel = rounded === 1 ? unit : pluralizeUnit(unit)
  return `${rounded} ${unitLabel} ${name}`
}
