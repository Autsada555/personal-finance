import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Archive, Landmark, Plus, WalletCards } from 'lucide-react'
import { useState } from 'react'
import { api, APIError } from '../api/client'
import { Button, Card, EmptyState, Field, Input } from '../components/ui'
import { formatMoney } from '../lib/format'

export function AccountsPage() {
  const [adding, setAdding] = useState(false)
  const queryClient = useQueryClient()
  const accounts = useQuery({ queryKey: ['accounts'], queryFn: api.accounts })
  const create = useMutation({
    mutationFn: (form: HTMLFormElement) => {
      const values = Object.fromEntries(new FormData(form).entries()) as Record<string, string>
      return api.createAccount(values)
    },
    onSuccess: () => { void queryClient.invalidateQueries({ queryKey: ['accounts'] }); setAdding(false) },
  })
  return (
    <div className="mx-auto max-w-7xl enter">
      <header className="flex flex-wrap items-end justify-between gap-4"><div><p className="text-sm font-semibold text-mint-dark">สมุดบัญชี</p><h1 className="mt-1 text-3xl font-semibold tracking-[-.035em]">บัญชีการเงิน</h1><p className="mt-2 text-black/50">ยอดคำนวณจาก ledger ไม่ใช่ค่าที่แก้ไขโดยตรง</p></div><Button onClick={() => setAdding((value) => !value)}><Plus size={18} /> เพิ่มบัญชี</Button></header>
      {adding ? (
        <Card className="mt-7 border-mint/20">
          <form className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4" onSubmit={(event) => { event.preventDefault(); create.mutate(event.currentTarget) }}>
            <Field label="ชื่อบัญชี"><Input name="name" required maxLength={120} placeholder="บัญชีเงินเดือน" /></Field>
            <Field label="ประเภท"><select name="type" required className="min-h-11 rounded-xl border border-black/10 bg-white px-3"><option value="bank">ธนาคาร</option><option value="cash">เงินสด</option><option value="savings">ออมทรัพย์</option><option value="digital_wallet">กระเป๋าดิจิทัล</option><option value="credit_card">บัตรเครดิต</option><option value="loan">เงินกู้</option><option value="investment">ลงทุน</option><option value="other">อื่น ๆ</option></select></Field>
            <Field label="สกุลเงิน"><select name="currency_code" className="min-h-11 rounded-xl border border-black/10 bg-white px-3"><option>THB</option><option>USD</option><option>JPY</option><option>EUR</option><option>CNY</option></select></Field>
            <Field label="ยอดเปิดบัญชี"><Input name="opening_balance" inputMode="decimal" defaultValue="0.00" required /></Field>
            <Field label="วันที่เปิดยอด"><Input name="opening_date" type="date" defaultValue={new Date().toISOString().slice(0, 10)} required /></Field>
            <Field label="สถาบัน"><Input name="institution" placeholder="ไม่บังคับ" /></Field>
            <Field label="เลขบัญชีแบบปิดบัง"><Input name="account_identifier_masked" placeholder="•••• 1234" /></Field>
            <div className="flex items-end gap-2"><Button type="submit" disabled={create.isPending}>{create.isPending ? 'กำลังบันทึก…' : 'บันทึกบัญชี'}</Button><button type="button" className="min-h-11 px-3 text-sm" onClick={() => setAdding(false)}>ยกเลิก</button></div>
            {create.error ? <p role="alert" className="sm:col-span-2 xl:col-span-4 text-sm text-red-700">{create.error instanceof APIError ? create.error.message : 'ไม่สามารถบันทึกบัญชีได้'}</p> : null}
          </form>
        </Card>
      ) : null}
      <section className="mt-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {accounts.data?.accounts.map((account) => (
          <Card key={account.id}>
            <div className="flex items-start justify-between"><span className={`grid size-11 place-items-center rounded-xl ${account.balance_side === 'liability' ? 'bg-orange-50 text-orange-700' : 'bg-emerald-50 text-emerald-700'}`}>{account.type === 'cash' ? <WalletCards size={20} /> : <Landmark size={20} />}</span>{account.is_archived ? <span title="เก็บถาวร"><Archive size={17} className="text-black/35" /></span> : null}</div>
            <p className="mt-5 text-sm font-medium text-black/55">{account.name}</p><p className="mt-1 text-2xl font-semibold tracking-tight">{formatMoney(account.calculated_balance, account.currency_code)}</p>
            <div className="mt-5 flex justify-between border-t border-black/6 pt-3 text-xs text-black/45"><span>{account.type.replace('_', ' ')}</span><span>{account.account_identifier_masked ?? account.currency_code}</span></div>
          </Card>
        ))}
      </section>
      {!accounts.isLoading && accounts.data?.accounts.length === 0 ? <div className="mt-8"><EmptyState title="ยังไม่มีบัญชี" detail="เพิ่มเงินสด ธนาคาร บัตรเครดิต หรือบัญชีลงทุนเพื่อเริ่มต้น" /></div> : null}
    </div>
  )
}

