import { describe, expect, it } from 'vitest'
import { formatIngredientLine } from './formatIngredient'

describe('formatIngredientLine', () => {
  it('omits the unit entirely for count-based "piece" ingredients', () => {
    expect(formatIngredientLine(6, 'piece', 'large eggs')).toBe('6 large eggs')
  })

  it('is case-insensitive when detecting "piece"', () => {
    expect(formatIngredientLine(1, 'Piece', 'onion')).toBe('1 onion')
  })

  it('keeps a real unit singular at quantity 1', () => {
    expect(formatIngredientLine(1, 'cup', 'milk')).toBe('1 cup milk')
    expect(formatIngredientLine(1, 'tablespoon', 'butter')).toBe('1 tablespoon butter')
  })

  it('pluralizes a real unit at quantities other than 1', () => {
    expect(formatIngredientLine(5, 'tablespoon', 'butter')).toBe('5 tablespoons butter')
    expect(formatIngredientLine(2, 'cup', 'flour')).toBe('2 cups flour')
    expect(formatIngredientLine(0.5, 'teaspoon', 'salt')).toBe('0.5 teaspoons salt')
    expect(formatIngredientLine(0, 'gram', 'sugar')).toBe('0 grams sugar')
  })

  it('rounds float noise from grocery-list merge math to 2 decimal places', () => {
    expect(formatIngredientLine(430.19399999999996, 'gram', 'baby spinach')).toBe('430.19 grams baby spinach')
    expect(formatIngredientLine(335.443261184, 'gram', 'butter')).toBe('335.44 grams butter')
  })

  it('rounds float noise up to a whole number correctly', () => {
    expect(formatIngredientLine(1.9999999999999998, 'cup', 'flour')).toBe('2 cups flour')
  })

  it('treats a quantity that rounds to 1 as singular', () => {
    expect(formatIngredientLine(0.9999999999999998, 'cup', 'flour')).toBe('1 cup flour')
  })
})
