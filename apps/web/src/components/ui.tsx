import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from 'react'

export function Button({ className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      className={`inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-mint-dark px-4 py-2.5 font-semibold text-white shadow-sm transition hover:bg-mint disabled:cursor-not-allowed disabled:opacity-55 ${className}`}
      {...props}
    />
  )
}

export function Input({ className = '', ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={`min-h-11 w-full rounded-xl border border-black/10 bg-white px-3.5 py-2.5 text-ink shadow-sm transition placeholder:text-black/35 focus:border-mint focus:outline-none ${className}`}
      {...props}
    />
  )
}

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-2xl border border-black/6 bg-white p-5 shadow-[0_12px_34px_rgba(12,42,34,.07)] ${className}`}>{children}</section>
}

export function Field({ label, error, children }: { label: string; error?: string | undefined; children: ReactNode }) {
  return (
    <label className="grid gap-1.5 text-sm font-medium text-ink/80">
      {label}
      {children}
      {error ? <span className="text-xs font-normal text-red-700">{error}</span> : null}
    </label>
  )
}

export function EmptyState({ title, detail }: { title: string; detail: string }) {
  return (
    <div className="rounded-2xl border border-dashed border-black/15 bg-white/55 px-6 py-12 text-center">
      <p className="font-semibold">{title}</p>
      <p className="mt-1 text-sm text-black/55">{detail}</p>
    </div>
  )
}
