import { useMutation, useQueries, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, CircleDollarSign, Landmark, Plus, Target, WalletCards } from 'lucide-react'
import { useState } from 'react'
import { api, APIError } from '../api/client'
import { useAuth } from '../app/auth'
import { Button, Card, EmptyState, Field, Input } from '../components/ui'
import { formatDate, formatMoney } from '../lib/format'

type Kind = 'budgets' | 'goals' | 'bills' | 'subscriptions' | 'debts' | 'assets'
const labels: Record<Kind, string> = { budgets: 'งบประมาณ', goals: 'เป้าหมาย', bills: 'บิล', subscriptions: 'สมาชิก', debts: 'หนี้', assets: 'ทรัพย์สิน' }

function today() { return new Date().toISOString().slice(0, 10) }
function monthEnd() { const date = new Date(); return new Date(date.getFullYear(), date.getMonth() + 1, 0).toISOString().slice(0, 10) }

export function PlanningPage() {
  const { user } = useAuth()
  const [kind, setKind] = useState<Kind | null>(null)
  const queryClient = useQueryClient()
  const [budgets, goals, bills, subscriptions, debts, assets] = useQueries({ queries: [
    { queryKey: ['budgets'], queryFn: api.budgets }, { queryKey: ['goals'], queryFn: api.goals },
    { queryKey: ['bills'], queryFn: api.bills }, { queryKey: ['subscriptions'], queryFn: api.subscriptions },
    { queryKey: ['debts'], queryFn: api.debts }, { queryKey: ['assets'], queryFn: api.assets },
  ] })
  const create = useMutation({
    mutationFn: ({ resource, form }: { resource: Kind; form: HTMLFormElement }) => {
      const values = Object.fromEntries(new FormData(form).entries()) as Record<string, string>
      const currency = user?.default_currency ?? 'THB'
      const payload: Record<string, unknown> = { ...values, currency_code: currency }
      if (resource === 'budgets') Object.assign(payload, { period_type: 'monthly', rollover_mode: 'none', alert_threshold: '80' })
      if (resource === 'goals') Object.assign(payload, { opening_amount: '0', priority: 0 })
      if (resource === 'bills') Object.assign(payload, { autopay: false })
      if (resource === 'subscriptions') Object.assign(payload, { status: 'active' })
      return api.createPlanning(resource, payload)
    },
    onSuccess: () => { void queryClient.invalidateQueries(); setKind(null) },
  })
  const sections = [
    { title: 'งบประมาณ', icon: CircleDollarSign, items: budgets.data?.budgets ?? [], render: (item: NonNullable<typeof budgets.data>['budgets'][number]) => <><b>{item.name}</b><span>{formatMoney(item.budget_amount, item.currency_code)} · {formatDate(item.start_date)}–{formatDate(item.end_date)}</span></> },
    { title: 'เป้าหมาย', icon: Target, items: goals.data?.goals ?? [], render: (item: NonNullable<typeof goals.data>['goals'][number]) => <><b>{item.name}</b><span>{formatMoney(item.current_amount, item.currency_code)} / {formatMoney(item.target_amount, item.currency_code)}</span></> },
    { title: 'บิลที่กำลังมา', icon: CalendarClock, items: bills.data?.bills ?? [], render: (item: NonNullable<typeof bills.data>['bills'][number]) => <><b>{item.name}</b><span>{formatMoney(item.amount, item.currency_code)} · {formatDate(item.due_date)} · {item.status}</span></> },
    { title: 'สมาชิกและบริการ', icon: WalletCards, items: subscriptions.data?.subscriptions ?? [], render: (item: NonNullable<typeof subscriptions.data>['subscriptions'][number]) => <><b>{item.provider}</b><span>{formatMoney(item.amount, item.currency_code)} / {item.billing_cycle}</span></> },
    { title: 'หนี้', icon: Landmark, items: debts.data?.debts ?? [], render: (item: NonNullable<typeof debts.data>['debts'][number]) => <><b>{item.name}</b><span>คงเหลือ {formatMoney(item.remaining_balance, item.currency_code)}</span></> },
    { title: 'ทรัพย์สินประเมิน', icon: Landmark, items: assets.data?.assets ?? [], render: (item: NonNullable<typeof assets.data>['assets'][number]) => <><b>{item.name}</b><span>{formatMoney(item.current_estimated_value, item.currency_code)} · {item.valuation_source}</span></> },
  ]
  return <div className="mx-auto max-w-7xl enter">
    <header><p className="text-sm font-semibold text-mint-dark">แผนการเงิน</p><h1 className="mt-1 text-3xl font-semibold tracking-[-.035em]">วางแผนสิ่งที่กำลังจะเกิด</h1><p className="mt-2 text-black/50">งบ บิล เป้าหมาย หนี้ และมูลค่าประเมินแยกจากสมุดบัญชีอย่างชัดเจน</p></header>
	<div className="mt-6 flex flex-wrap gap-2">{(Object.keys(labels) as Kind[]).map((item) => <Button key={item} className={kind === item ? '' : 'bg-white text-ink hover:bg-black/5'} onClick={() => setKind(kind === item ? null : item)}><Plus size={16} /> {labels[item]}</Button>)}</div>
    {kind ? <Card className="mt-5"><form className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" onSubmit={(event) => { event.preventDefault(); create.mutate({ resource: kind, form: event.currentTarget }) }}><PlanningFields kind={kind} /><div className="flex items-end"><Button type="submit" disabled={create.isPending}>บันทึก{labels[kind]}</Button></div>{create.error ? <p role="alert" className="text-sm text-red-700 sm:col-span-2 lg:col-span-4">{create.error instanceof APIError ? create.error.message : 'ไม่สามารถบันทึกได้'}</p> : null}</form></Card> : null}
    <section className="mt-8 grid gap-5 md:grid-cols-2 xl:grid-cols-3">{sections.map(({ title, icon: Icon, items, render }) => <Card key={title}><div className="flex items-center gap-2"><Icon size={18} className="text-mint-dark"/><h2 className="font-semibold">{title}</h2></div><div className="mt-4 divide-y divide-black/6">{items.slice(0, 5).map((item) => <div key={item.id} className="flex flex-col gap-1 py-3 text-sm">{render(item as never)}</div>)}</div>{items.length === 0 ? <EmptyState title={`ยังไม่มี${title}`} detail="เพิ่มข้อมูลเมื่อพร้อม ระบบจะไม่สร้างตัวเลขสมมติให้คุณ" /> : null}</Card>)}</section>
  </div>
}

function PlanningFields({ kind }: { kind: Kind }) {
  if (kind === 'budgets') return <><Field label="ชื่องบ"><Input name="name" required /></Field><Field label="จำนวน"><Input name="budget_amount" inputMode="decimal" required /></Field><Field label="เริ่ม"><Input name="start_date" type="date" defaultValue={today()} required /></Field><Field label="สิ้นสุด"><Input name="end_date" type="date" defaultValue={monthEnd()} required /></Field></>
  if (kind === 'goals') return <><Field label="ชื่อเป้าหมาย"><Input name="name" required /></Field><Field label="ประเภท"><Input name="goal_type" defaultValue="custom" required /></Field><Field label="ยอดเป้าหมาย"><Input name="target_amount" inputMode="decimal" required /></Field><Field label="วันที่เป้าหมาย"><Input name="target_date" type="date" /></Field></>
  if (kind === 'bills') return <><Field label="ชื่อบิล"><Input name="name" required /></Field><Field label="จำนวน"><Input name="amount" inputMode="decimal" required /></Field><Field label="วันครบกำหนด"><Input name="due_date" type="date" defaultValue={today()} required /></Field><Field label="รอบ"><Input name="recurrence" placeholder="monthly" /></Field></>
  if (kind === 'subscriptions') return <><Field label="ผู้ให้บริการ"><Input name="provider" required /></Field><Field label="แพ็กเกจ"><Input name="plan" /></Field><Field label="จำนวน"><Input name="amount" inputMode="decimal" required /></Field><Field label="รอบเรียกเก็บ"><select name="billing_cycle" defaultValue="monthly" className="min-h-11 rounded-xl border border-black/10 bg-white px-3"><option value="weekly">weekly</option><option value="monthly">monthly</option><option value="quarterly">quarterly</option><option value="annual">annual</option></select></Field><Field label="รอบถัดไป"><Input name="next_billing_date" type="date" /></Field></>
  if (kind === 'debts') return <><Field label="ชื่อหนี้"><Input name="name" required /></Field><Field label="ประเภท"><Input name="debt_type" defaultValue="other" required /></Field><Field label="เงินต้น"><Input name="original_principal" inputMode="decimal" required /></Field><Field label="ดอกเบี้ยต่อปี (ทศนิยม)"><Input name="interest_rate" inputMode="decimal" placeholder="0.05" /></Field><Field label="ยอดชำระ"><Input name="payment_amount" inputMode="decimal" /></Field><Field label="ความถี่"><Input name="payment_frequency" defaultValue="monthly" /></Field></>
  return <><Field label="ชื่อทรัพย์สิน"><Input name="name" required /></Field><Field label="ประเภท"><Input name="category" defaultValue="other" required /></Field><Field label="มูลค่าประเมิน"><Input name="current_estimated_value" inputMode="decimal" required /></Field><Field label="วันที่ประเมิน"><Input name="valuation_date" type="date" defaultValue={today()} required /></Field><Field label="ราคาซื้อ"><Input name="purchase_value" inputMode="decimal" /></Field><Field label="บันทึก"><Input name="notes" /></Field></>
}
