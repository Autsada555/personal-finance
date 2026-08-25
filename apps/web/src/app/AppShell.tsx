import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowLeftRight, BarChart3, Database, LayoutDashboard, LogOut, Menu, Target, WalletCards, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { api } from '../api/client'
import { useAuth } from './auth'

const navigation = [
  { to: '/', icon: LayoutDashboard, key: 'dashboard' },
  { to: '/accounts', icon: WalletCards, key: 'accounts' },
  { to: '/transactions', icon: ArrowLeftRight, key: 'transactions' },
  { to: '/planning', icon: Target, key: 'planning' },
  { to: '/portfolio', icon: BarChart3, key: 'portfolio' },
  { to: '/data', icon: Database, key: 'data' },
]

export function AppShell() {
  const [open, setOpen] = useState(false)
  const { t } = useTranslation()
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const logout = useMutation({
    mutationFn: api.logout,
    onSettled: () => {
      setUser(null)
      queryClient.clear()
      void navigate('/login')
    },
  })
  return (
    <div className="min-h-screen bg-canvas lg:grid lg:grid-cols-[248px_1fr]">
      <button aria-label="เปิดเมนู" className="fixed right-4 top-4 z-40 grid size-11 place-items-center rounded-xl bg-ink text-white shadow-lg lg:hidden" onClick={() => setOpen(true)}><Menu size={20} /></button>
      {open ? <button aria-label="ปิดเมนู" className="fixed inset-0 z-40 bg-black/30 lg:hidden" onClick={() => setOpen(false)} /> : null}
      <aside className={`fixed inset-y-0 left-0 z-50 flex w-[248px] flex-col bg-ink px-4 py-5 text-white transition-transform lg:sticky lg:top-0 lg:h-screen ${open ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'}`}>
        <div className="flex items-center justify-between px-2">
          <div className="flex items-center gap-3 font-semibold"><span className="grid size-9 place-items-center rounded-xl bg-lime text-ink">PF</span> personal finance</div>
          <button aria-label="ปิดเมนู" className="lg:hidden" onClick={() => setOpen(false)}><X size={20} /></button>
        </div>
        <nav className="mt-9 grid gap-1" aria-label="เมนูหลัก">
          {navigation.map(({ to, icon: Icon, key }) => (
            <NavLink key={to} to={to} end={to === '/'} onClick={() => setOpen(false)} className={({ isActive }) => `flex items-center gap-3 rounded-xl px-3 py-3 text-sm font-medium transition ${isActive ? 'bg-white text-ink' : 'text-white/65 hover:bg-white/8 hover:text-white'}`}>
              <Icon size={19} /> {t(key)}
            </NavLink>
          ))}
        </nav>
        <div className="mt-auto rounded-2xl border border-white/10 bg-white/5 p-3">
          <p className="truncate text-sm font-semibold">{user?.display_name}</p>
          <p className="truncate text-xs text-white/50">{user?.email}</p>
          <button className="mt-3 flex w-full items-center gap-2 rounded-lg py-2 text-sm text-white/65 hover:text-white" onClick={() => logout.mutate()}><LogOut size={16} /> {t('signOut')}</button>
        </div>
      </aside>
      <main className="min-w-0 px-4 pb-12 pt-20 sm:px-8 lg:px-10 lg:pt-8"><Outlet /></main>
    </div>
  )
}
