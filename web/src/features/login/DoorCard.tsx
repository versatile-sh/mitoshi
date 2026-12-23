import type { ReactNode } from 'react'
import { Logo, Wordmark } from '../../shell/Logo'
import './login.css'

type DoorCardProps = { title: string; className?: string; children: ReactNode }

/** The one card of a page that stands outside the app, such as the sign-in: the mark, a title, and what to do. */
export const DoorCard = ({ title, className = '', children }: DoorCardProps) => (
  <main className="lg-page">
    <section className={`lg-card ${className}`.trim()} aria-labelledby="lg-title">
      <header className="login-head">
        <Logo size={24} flush />
        <Wordmark />
      </header>
      <h1 id="lg-title" className="lg-title">
        {title}
      </h1>
      {children}
    </section>
  </main>
)
