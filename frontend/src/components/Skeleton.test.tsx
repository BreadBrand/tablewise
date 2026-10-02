import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { RecipeDetailSkeleton, RecipeListSkeleton } from './Skeleton'

describe('RecipeListSkeleton', () => {
  it('announces a loading status and hides the placeholder rows', () => {
    const { container } = render(<RecipeListSkeleton />)

    expect(screen.getByRole('status')).toHaveTextContent('Loading…')
    expect(container.querySelector('ul')).toHaveAttribute('aria-hidden', 'true')
  })
})

describe('RecipeDetailSkeleton', () => {
  it('announces a loading status', () => {
    render(<RecipeDetailSkeleton />)

    expect(screen.getByRole('status')).toHaveTextContent('Loading…')
  })
})
