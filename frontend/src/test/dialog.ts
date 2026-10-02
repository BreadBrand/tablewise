import { screen, within } from '@testing-library/react'

export function dialogButton(name: string): HTMLElement {
  return within(screen.getByRole('dialog')).getByRole('button', { name })
}
