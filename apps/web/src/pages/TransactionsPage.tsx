import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowDownLeft, ArrowRightLeft, ArrowUpRight, Plus } from 'lucide-react'
import { useState } from 'react'
import { api, APIError } from '../api/client'
import { Button, Card, EmptyState, Field, Input } from '../components/ui'
import { formatDate, formatMoney } from '../lib/format'

export function TransactionsPage() {
	const [formMode, setFormMode] = useState<'transaction' | 'transfer' | null>(null)
  const queryClient = useQueryClient()
  const accounts = useQuery({ queryKey: ['accounts'], queryFn: api.accounts })
  const categories = useQuery({ queryKey: ['categories'], queryFn: api.categories })
  const transactions = useQuery({ queryKey: ['transactions', 50], queryFn: () => api.transactions(50) })
  const create = useMutation({
    mutationFn: (form: HTMLFormElement) => {
      const values = Object.fromEntries(new FormData(form).entries()) as Record<string, string>
      const account = accounts.data?.accounts.find((item) => item.id === values.account_id)
      return api.createTransaction({ ...values, currency_code: account?.currency_code ?? 'THB', status: 'posted' })
    },
		onSuccess: () => { void queryClient.invalidateQueries(); setFormMode(null) },
	})
	const createTransfer = useMutation({
		mutationFn: (form: HTMLFormElement) => {
			const values = Object.fromEntries(new FormData(form).entries()) as Record<string, string>
			return api.createTransfer({ ...values, fee: values.fee || '0', status: 'posted' })
		},
		onSuccess: () => { void queryClient.invalidateQueries(); setFormMode(null) },
	})
	return (
		<div className="mx-auto max-w-7xl enter">
			<header className="flex flex-wrap items-end justify-between gap-4"><div><p className="text-sm font-semibold text-mint-dark">กระแสเงิน</p><h1 className="mt-1 text-3xl font-semibold tracking-[-.035em]">รายการเงิน</h1><p className="mt-2 text-black/50">รายรับ รายจ่าย และการโอนที่ตรวจสอบย้อนกลับได้</p></div><div className="flex flex-wrap gap-2"><Button onClick={() => setFormMode((value) => value === 'transaction' ? null : 'transaction')} disabled={!accounts.data?.accounts.length}><Plus size={18} /> เพิ่มรายการ</Button><Button className="bg-blue-700 hover:bg-blue-800" onClick={() => setFormMode((value) => value === 'transfer' ? null : 'transfer')} disabled={(accounts.data?.accounts.length ?? 0) < 2}><ArrowRightLeft size={18} /> โอนระหว่างบัญชี</Button></div></header>
			{formMode === 'transaction' ? (
				<Card className="mt-7 border-mint/20">
          <form className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" onSubmit={(event) => { event.preventDefault(); create.mutate(event.currentTarget) }}>
            <Field label="ประเภท"><select name="type" className="min-h-11 rounded-xl border border-black/10 bg-white px-3"><option value="expense">รายจ่าย</option><option value="income">รายรับ</option></select></Field>
            <Field label="จำนวน"><Input name="amount" inputMode="decimal" placeholder="0.00" required /></Field>
            <Field label="บัญชี"><select name="account_id" required className="min-h-11 rounded-xl border border-black/10 bg-white px-3">{accounts.data?.accounts.map((account) => <option key={account.id} value={account.id}>{account.name} · {account.currency_code}</option>)}</select></Field>
            <Field label="หมวดหมู่"><select name="category_id" required className="min-h-11 rounded-xl border border-black/10 bg-white px-3"><option value="">เลือกหมวดหมู่</option>{categories.data?.categories.map((category) => <option key={category.id} value={category.id}>{category.name} · {category.kind}</option>)}</select></Field>
            <Field label="วันที่"><Input name="transaction_date" type="date" defaultValue={new Date().toISOString().slice(0, 10)} required /></Field>
            <Field label="รายละเอียด"><Input name="description" placeholder="อาหารกลางวัน" /></Field>
            <Field label="บันทึก"><Input name="notes" placeholder="ไม่บังคับ" /></Field>
            <div className="flex items-end"><Button type="submit" disabled={create.isPending}>{create.isPending ? 'กำลังบันทึก…' : 'บันทึกรายการ'}</Button></div>
            {create.error ? <p role="alert" className="lg:col-span-4 text-sm text-red-700">{create.error instanceof APIError ? create.error.message : 'ไม่สามารถบันทึกรายการได้'}</p> : null}
          </form>
				</Card>
			) : null}
			{formMode === 'transfer' ? (
				<Card className="mt-7 border-blue-200">
					<form className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" onSubmit={(event) => { event.preventDefault(); createTransfer.mutate(event.currentTarget) }}>
						<Field label="จากบัญชี"><select name="source_account_id" required className="min-h-11 rounded-xl border border-black/10 bg-white px-3">{accounts.data?.accounts.map((account) => <option key={account.id} value={account.id}>{account.name} · {account.currency_code}</option>)}</select></Field>
						<Field label="ไปบัญชี"><select name="destination_account_id" required className="min-h-11 rounded-xl border border-black/10 bg-white px-3"><option value="">เลือกบัญชีปลายทาง</option>{accounts.data?.accounts.map((account) => <option key={account.id} value={account.id}>{account.name} · {account.currency_code}</option>)}</select></Field>
						<Field label="ยอดที่ออก"><Input name="source_amount" inputMode="decimal" placeholder="0.00" required /></Field>
						<Field label="ยอดที่เข้า"><Input name="destination_amount" inputMode="decimal" placeholder="0.00" required /></Field>
						<Field label="ค่าธรรมเนียม"><Input name="fee" inputMode="decimal" placeholder="0.00" /></Field>
						<Field label="วันที่"><Input name="transaction_date" type="date" defaultValue={new Date().toISOString().slice(0, 10)} required /></Field>
						<Field label="รายละเอียด"><Input name="description" placeholder="โอนเงินออม" /></Field>
						<Field label="บันทึก"><Input name="notes" placeholder="ไม่บังคับ" /></Field>
						<Field label="อัตราแลกเปลี่ยน (ถ้ามี)"><Input name="exchange_rate" inputMode="decimal" placeholder="เฉพาะต่างสกุล" /></Field>
						<Field label="วันที่อัตราแลกเปลี่ยน"><Input name="exchange_rate_date" type="date" /></Field>
						<Field label="แหล่งอัตราแลกเปลี่ยน"><Input name="exchange_rate_provider" placeholder="เช่น อัตราจริงจากธนาคาร" /></Field>
						<div className="flex items-end"><Button type="submit" disabled={createTransfer.isPending}>{createTransfer.isPending ? 'กำลังบันทึก…' : 'บันทึกการโอน'}</Button></div>
						{createTransfer.error ? <p role="alert" className="lg:col-span-4 text-sm text-red-700">{createTransfer.error instanceof APIError ? createTransfer.error.message : 'ไม่สามารถบันทึกการโอนได้'}</p> : null}
					</form>
				</Card>
			) : null}
      <Card className="mt-8 overflow-hidden p-0">
        <div className="hidden grid-cols-[1fr_160px_150px_140px] border-b border-black/6 bg-black/[.025] px-5 py-3 text-xs font-semibold uppercase tracking-wider text-black/40 md:grid"><span>รายการ</span><span>วันที่</span><span>สถานะ</span><span className="text-right">จำนวน</span></div>
        <div className="divide-y divide-black/6">
          {transactions.data?.transactions.map((transaction) => {
            const positive = transaction.type === 'income' || transaction.type === 'refund'
            const Icon = transaction.type === 'transfer' ? ArrowRightLeft : positive ? ArrowDownLeft : ArrowUpRight
            return <div key={transaction.id} className="grid gap-3 px-5 py-4 md:grid-cols-[1fr_160px_150px_140px] md:items-center"><div className="flex min-w-0 items-center gap-3"><span className={`grid size-10 shrink-0 place-items-center rounded-xl ${positive ? 'bg-emerald-50 text-emerald-700' : transaction.type === 'transfer' ? 'bg-blue-50 text-blue-700' : 'bg-orange-50 text-orange-700'}`}><Icon size={18} /></span><div className="min-w-0"><p className="truncate font-medium">{transaction.description || transaction.type}</p><p className="text-xs text-black/40">{transaction.type}</p></div></div><span className="text-sm text-black/55">{formatDate(transaction.transaction_date)}</span><span><span className={`rounded-full px-2.5 py-1 text-xs font-medium ${transaction.status === 'posted' ? 'bg-emerald-50 text-emerald-800' : transaction.status === 'pending' ? 'bg-amber-50 text-amber-800' : 'bg-gray-100 text-gray-600'}`}>{transaction.status}</span></span><span className={`text-right font-semibold tabular-nums ${positive ? 'text-emerald-700' : ''}`}>{positive ? '+' : transaction.type === 'transfer' ? '' : '−'}{formatMoney(transaction.amount, transaction.currency_code)}</span></div>
          })}
        </div>
        {!transactions.isLoading && transactions.data?.transactions.length === 0 ? <EmptyState title="ยังไม่มีรายการ" detail="เพิ่มรายรับหรือรายจ่ายแรกของคุณ" /> : null}
      </Card>
    </div>
  )
}
