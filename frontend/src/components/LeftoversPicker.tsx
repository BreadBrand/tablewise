import type { SelectedRecipe } from './RecipePicker'
import styles from './LeftoversPicker.module.css'

interface Props {
  options: SelectedRecipe[]
  onPick: (recipeId: string) => void
}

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
