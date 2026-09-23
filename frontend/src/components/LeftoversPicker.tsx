import type { SelectedRecipe } from './RecipePicker'
import styles from './LeftoversPicker.module.css'

interface Props {
  options: SelectedRecipe[]
  onPick: (recipeId: string) => void
}

// A plain tap-to-pick list of recipes already planned elsewhere this week
// -- no search, since the list is short by nature (it's this week's meals,
// not the whole library). Reused by both PlanSlotCell (desktop, rendered
// inline) and MobilePlannerView (mobile, rendered inside a BottomSheet) so
// "assign a leftovers slot" looks and behaves the same on both surfaces.
export function LeftoversPicker({ options, onPick }: Props) {
  if (options.length === 0) {
    return <p className={styles.empty}>Nothing planned yet this week.</p>
  }

  return (
    <div className={styles.list}>
      {options.map((option) => (
        <button key={option.id} type="button" className={styles.item} onClick={() => onPick(option.id)}>
          {option.title}
        </button>
      ))}
    </div>
  )
}
