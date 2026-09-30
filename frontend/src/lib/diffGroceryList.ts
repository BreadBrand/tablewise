import type { GroceryList, GroceryListItem } from './api'

export interface GroceryListDiff {
  added: GroceryListItem[]
  removed: GroceryListItem[]
  /** The new version of items whose checked state, quantity, or unit changed. */
  changed: GroceryListItem[]
  unitChanged: GroceryListItem[]
}

export function diffGroceryList(prev: GroceryList, next: GroceryList): GroceryListDiff {
  const before = new Map(prev.items.map((item) => [item.id, item]))
  const after = new Map(next.items.map((item) => [item.id, item]))

  return {
    added: next.items.filter((item) => !before.has(item.id)),
    removed: prev.items.filter((item) => !after.has(item.id)),
    changed: next.items.filter((item) => {
      const old = before.get(item.id)
      return (
        old !== undefined &&
        (old.isChecked !== item.isChecked || old.quantity !== item.quantity || old.unit !== item.unit)
      )
    }),
    unitChanged: next.items.filter((item) => {
      const old = before.get(item.id)
      return old !== undefined && old.unit !== item.unit
    }),
  }
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function phrase(items: GroceryListItem[], verb: string): string | null {
  if (items.length === 0) return null
  if (items.length === 1) return `${capitalize(items[0].ingredientName)} ${verb}`
  return `${items.length} items ${verb}`
}

/**
 * Toast wording for a remote change. Only additions and removals get a toast:
 * two people shopping the same list would otherwise produce a constant stream
 * of "checked off" messages, so check-offs are highlight-only.
 */
export function describeDiff(diff: GroceryListDiff): string | null {
  const parts = [phrase(diff.added, 'added'), phrase(diff.removed, 'removed')].filter(
    (part): part is string => part !== null,
  )
  return parts.length > 0 ? parts.join('. ') : null
}
