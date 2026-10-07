import { Link } from 'react-router-dom'
import styles from './LandingPage.module.css'

const TEASER_RECIPES = [
  'Yogurt Parfait',
  'German Pancakes',
  'Lemon-Garlic Shrimp Pasta',
  'Chicken Francese',
  'Kalbi Ribs (Korean Short Ribs)',
  "Shepherd's Pie (Cauliflower Rice Topping)",
]

function CalendarIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="5" width="18" height="16" rx="2" />
      <path d="M3 10h18M8 3v4M16 3v4" />
      <path d="m9 15 2 2 4-4" />
    </svg>
  )
}

function ListIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="m4 6 1.5 1.5L8 5" />
      <path d="m4 12 1.5 1.5L8 11" />
      <path d="m4 18 1.5 1.5L8 17" />
      <path d="M12 6h8M12 12h8M12 18h8" />
    </svg>
  )
}

function CoinIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v10M9.5 9.5c0-1.4 1.1-2.5 2.5-2.5s2.5.7 2.5 2-1 1.5-2.5 2-2.5.7-2.5 2 1.1 2 2.5 2 2.5-1.1 2.5-2.5" />
    </svg>
  )
}

export function LandingPage() {
  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <Link to="/" className={styles.brand}>
          <img src="/logo-1.svg" alt="" width="30" height="19" className={styles.brandMark} />
          Tablewise
        </Link>
        <div className={styles.headerActions}>
          <Link to="/login" className={styles.loginLink}>
            Log in
          </Link>
          <Link to="/signup" className="btn">
            Get Started Free
          </Link>
        </div>
      </header>

      <main>
        <section className={styles.hero}>
          <div>
            <h1 className={styles.heroHeadline}>
              Plan your week. <em>Save money.</em> Eat well.
            </h1>
            <p className={styles.heroSubhead}>
              Tablewise turns your recipes into a weekly meal plan and an automatically merged grocery list &mdash; so
              you buy exactly what you need, and nothing goes to waste.
            </p>
            <Link to="/signup" className={`btn ${styles.heroCta}`}>
              Get Started Free
            </Link>
            <p className={styles.heroNote}>No credit card required.</p>
          </div>
          <div className={styles.heroArt}>
            <div className={styles.phoneBack}>
              <span className={`${styles.sideButton} ${styles.sideButtonPower}`} />
              <span className={styles.sideButton} />
              <span className={styles.sideButton} />
            </div>
            <div className={styles.phone}>
              <div className={styles.phoneNotch} />
              <div className={styles.phoneScreen}>
                <picture>
                  <source srcSet="/hero-grocery-list.webp" type="image/webp" />
                  <img
                    src="/hero-grocery-list.png"
                    alt="A grocery list in Tablewise, generated automatically from a week of planned recipes"
                    width="1170"
                    height="2293"
                    fetchPriority="high"
                  />
                </picture>
                <div className={styles.glisten} aria-hidden="true" />
              </div>
            </div>
          </div>
        </section>

        <section className={styles.features}>
          <div className={styles.featureCard}>
            <div className={`${styles.featureIcon} ${styles.rust}`}>
              <CalendarIcon />
            </div>
            <h2>Smart planning</h2>
            <p>Drag recipes onto a 7-day grid, stack multiple meals in a slot, and adjust servings on the fly.</p>
          </div>
          <div className={styles.featureCard}>
            <div className={`${styles.featureIcon} ${styles.olive}`}>
              <ListIcon />
            </div>
            <h2>Automated grocery lists</h2>
            <p>
              Duplicate ingredients merge automatically, units convert for you, and anything genuinely ambiguous gets
              flagged for a quick decision &mdash; not silently guessed.
            </p>
          </div>
          <div className={styles.featureCard}>
            <div className={`${styles.featureIcon} ${styles.moss}`}>
              <CoinIcon />
            </div>
            <h2>Buy only what you need</h2>
            <p>No more duplicate trips or forgotten ingredients &mdash; just a list built from the week you actually planned.</p>
          </div>
        </section>

        <section className={styles.teaser}>
          <h2>Start with recipes already in your library</h2>
          <p className={styles.teaserSubhead}>A starter set is loaded in for you on day one &mdash; edit, remove, or add your own anytime.</p>
          <div className={styles.teaserRow}>
            {TEASER_RECIPES.map((title) => (
              <span key={title} className={styles.teaserCard}>
                {title}
              </span>
            ))}
          </div>
        </section>

        <section className={styles.ctaBand}>
          <h2>Installs like an app, runs in your browser</h2>
          <p>Tablewise is a PWA &mdash; add it to your home screen for one-tap access, no app store required.</p>
          <Link to="/signup" className={`btn ${styles.ctaBandButton}`}>
            Get Started Free
          </Link>
        </section>
      </main>

      <footer className={styles.footer}>
        <span>&copy; {new Date().getFullYear()} Tablewise</span>
        <Link to="/login">Log in</Link>
      </footer>
    </div>
  )
}
