import { useQuery } from '@tanstack/react-query'
import { ArrowDownRight, ArrowUpRight, Landmark, PiggyBank, ReceiptText, ShieldCheck, TrendingUp } from 'lucide-react'
import { api } from '../api/client'
import { useAuth } from '../app/auth'
import { Card, EmptyState } from '../components/ui'
import { formatDate, formatMoney } from '../lib/format'

export function DashboardPage() {
  const { user } = useAuth()
  const accounts = useQuery({ queryKey: ['accounts'], queryFn: api.accounts })
  const transactions = useQuery({ queryKey: ['transactions', 8], queryFn: () => api.transactions(8) })
	const dashboard = useQuery({ queryKey: ['dashboard'], queryFn: api.dashboard })
  const activeAccounts = accounts.data?.accounts ?? []
  const recent = transactions.data?.transactions ?? []
	const today = new Intl.DateTimeFormat('th-TH', { dateStyle: 'long', timeZone: user?.timezone ?? 'Asia/Bangkok' }).format(new Date())
	const summary = dashboard.data?.dashboard.currencies.find((item) => item.currency_code === user?.default_currency)
  return (
    <div className="mx-auto max-w-7xl enter">
      <header className="flex flex-wrap items-end justify-between gap-4">
		<div><p className="text-sm font-semibold text-mint-dark">{today}</p><h1 className="mt-1 text-3xl font-semibold tracking-[-.035em] sm:text-4xl">สวัสดี {user?.display_name}</h1><p className="mt-2 text-black/50">ยอดแต่ละบัญชีคำนวณจากยอดเปิดบัญชีและรายการที่ลงบัญชีแล้ว</p></div>
        <div className="flex items-center gap-2 rounded-full bg-emerald-50 px-4 py-2 text-sm font-medium text-emerald-800"><ShieldCheck size={16} /> ข้อมูลเป็นส่วนตัว</div>
      </header>
      {summary ? <section className="mt-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {[
          { label: 'มูลค่าสุทธิ', value: summary.net_worth, icon: TrendingUp, tone: 'bg-emerald-50 text-emerald-800' },
          { label: 'รายรับเดือนนี้', value: summary.income, icon: ArrowDownRight, tone: 'bg-blue-50 text-blue-800' },
          { label: 'รายจ่ายสุทธิ', value: summary.net_expenses, icon: ReceiptText, tone: 'bg-orange-50 text-orange-800' },
          { label: 'เงินออม', value: summary.savings, icon: PiggyBank, tone: 'bg-violet-50 text-violet-800' },
        ].map(({ label, value, icon: Icon, tone }) => <Card key={label}><div className="flex items-center justify-between"><p className="text-sm text-black/50">{label}</p><span className={`grid size-9 place-items-center rounded-xl ${tone}`}><Icon size={17} /></span></div><p className="mt-5 text-2xl font-semibold tabular-nums">{formatMoney(value, summary.currency_code)}</p>{label === 'เงินออม' && summary.savings_rate_percent ? <p className="mt-1 text-xs text-black/45">อัตราออม {summary.savings_rate_percent}%</p> : null}</Card>)}
      </section> : null}
      <section className="mt-8 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {activeAccounts.slice(0, 3).map((account) => (
          <Card key={account.id} className="relative overflow-hidden bg-ink text-white">
            <div className="balance-grid absolute inset-0" />
            <div className="relative"><div className="flex items-center justify-between"><span className="text-sm text-white/55">{account.name}</span><Landmark size={18} className="text-lime" /></div><p className="mt-6 text-3xl font-semibold tracking-tight">{formatMoney(account.calculated_balance, account.currency_code)}</p><p className="mt-2 text-xs uppercase tracking-[.16em] text-white/40">{account.type.replace('_', ' ')}</p></div>
          </Card>
        ))}
      </section>
      {activeAccounts.length === 0 && !accounts.isLoading ? <div className="mt-8"><EmptyState title="ยังไม่มีบัญชีการเงิน" detail="เพิ่มบัญชีแรกเพื่อเริ่มสร้างสมุดบัญชีที่ถูกต้อง" /></div> : null}
      <section className="mt-8 grid gap-6 xl:grid-cols-[1.3fr_.7fr]">
        <Card>
          <div className="flex items-center justify-between"><div><p className="text-lg font-semibold">รายการล่าสุด</p><p className="text-sm text-black/45">เฉพาะข้อมูลที่ API ยืนยันสิทธิ์แล้ว</p></div></div>
          <div className="mt-5 divide-y divide-black/6">
            {recent.map((transaction) => (
              <div key={transaction.id} className="flex items-center gap-3 py-3.5">
                <span className={`grid size-10 place-items-center rounded-xl ${transaction.type === 'income' || transaction.type === 'refund' ? 'bg-emerald-50 text-emerald-700' : 'bg-orange-50 text-orange-700'}`}>{transaction.type === 'income' || transaction.type === 'refund' ? <ArrowDownRight size={18} /> : <ArrowUpRight size={18} />}</span>
                <div className="min-w-0 flex-1"><p className="truncate font-medium">{transaction.description || transaction.type}</p><p className="text-xs text-black/45">{formatDate(transaction.transaction_date)}</p></div>
                <p className="font-semibold tabular-nums">{formatMoney(transaction.amount, transaction.currency_code)}</p>
              </div>
            ))}
            {recent.length === 0 ? <p className="py-10 text-center text-sm text-black/45">ยังไม่มีรายการ</p> : null}
          </div>
        </Card>
        <Card className="bg-sand/70">
          <p className="text-lg font-semibold">หลักการของยอดเงิน</p>
          <p className="mt-4 text-sm leading-7 text-black/60">ยอดที่เห็นมาจากยอดเปิดบัญชี บวกผลของรายการสถานะ “ลงบัญชีแล้ว” รายการรอดำเนินการและรายการที่ยกเลิกจะไม่เปลี่ยนยอดจริง</p>
          <div className="mt-6 rounded-xl bg-white/65 p-4 text-sm"><p className="font-semibold">โอนระหว่างบัญชี</p><p className="mt-1 text-black/50">ย้ายตำแหน่งของเงิน แต่ไม่เพิ่มหรือลดมูลค่าสุทธิ</p></div>
        </Card>
      </section>
    </div>
  )
}
