import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { ShieldCheck, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { Navigate, useNavigate } from 'react-router-dom'
import { z } from 'zod'
import { api, APIError } from '../api/client'
import { useAuth } from '../app/auth'
import { Button, Field, Input } from '../components/ui'

const schema = z.object({
  display_name: z.string().trim().max(120).optional(),
  email: z.email('กรุณากรอกอีเมลให้ถูกต้อง'),
  password: z.string().min(12, 'รหัสผ่านต้องมีอย่างน้อย 12 ตัวอักษร').max(1024),
})

type FormValues = z.infer<typeof schema>

export function AuthPage() {
  const [registering, setRegistering] = useState(false)
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const form = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: { email: '', password: '', display_name: '' } })
  const mutation = useMutation({
    mutationFn: async (values: FormValues) => {
      if (registering) {
        if (!values.display_name?.trim()) throw new Error('กรุณากรอกชื่อที่ต้องการแสดง')
        return api.register({ email: values.email, password: values.password, display_name: values.display_name })
      }
      return api.login({ email: values.email, password: values.password })
    },
    onSuccess: ({ user: signedInUser }) => {
      setUser(signedInUser)
      void navigate('/')
    },
  })

  if (user) return <Navigate to="/" replace />
  const message = mutation.error instanceof APIError ? mutation.error.message : mutation.error?.message

  return (
    <main className="noise grid min-h-screen bg-canvas lg:grid-cols-[1.1fr_.9fr]">
      <section className="relative hidden overflow-hidden bg-ink p-12 text-white lg:flex lg:flex-col lg:justify-between">
        <div className="balance-grid absolute inset-0 opacity-70" />
        <div className="relative flex items-center gap-3 font-semibold tracking-tight">
          <span className="grid size-10 place-items-center rounded-xl bg-lime text-ink">PF</span>
          personal finance
        </div>
        <div className="relative max-w-xl enter">
          <p className="mb-5 inline-flex items-center gap-2 rounded-full border border-white/15 bg-white/7 px-4 py-2 text-sm text-lime">
            <Sparkles size={16} /> ระบบการเงินส่วนตัวที่เป็นของคุณจริง ๆ
          </p>
          <h1 className="text-5xl font-semibold leading-[1.1] tracking-[-.04em]">รู้ว่าเงินอยู่ที่ไหน<br />ก่อนวางแผนว่าจะไปไหน</h1>
          <p className="mt-6 max-w-lg text-lg leading-8 text-white/65">บันทึก วิเคราะห์ และวางแผนจากตัวเลขที่คำนวณอย่างตรงไปตรงมา ข้อมูลการเงินเป็นส่วนตัวตั้งแต่ต้นทาง</p>
        </div>
        <div className="relative flex items-center gap-2 text-sm text-white/55"><ShieldCheck size={17} /> ไม่มีการเชื่อมต่อธนาคารหรือโอนเงินจริง</div>
      </section>

      <section className="flex items-center justify-center px-5 py-12 sm:px-10">
        <div className="w-full max-w-md enter">
          <div className="mb-8 lg:hidden"><span className="grid size-11 place-items-center rounded-xl bg-ink font-semibold text-lime">PF</span></div>
          <p className="text-sm font-semibold uppercase tracking-[.18em] text-mint-dark">{registering ? 'เริ่มต้นใช้งาน' : 'ยินดีต้อนรับกลับ'}</p>
          <h2 className="mt-2 text-3xl font-semibold tracking-[-.03em]">{registering ? 'สร้างพื้นที่การเงินของคุณ' : 'เข้าสู่ระบบอย่างปลอดภัย'}</h2>
          <p className="mt-2 text-black/55">ค่าเริ่มต้นภาษาไทย สกุลเงินบาท และเขตเวลาเอเชีย/กรุงเทพฯ</p>

          <form className="mt-8 grid gap-4" onSubmit={(event) => void form.handleSubmit((values) => mutation.mutate(values))(event)}>
            {registering ? (
              <Field label="ชื่อที่แสดง" error={form.formState.errors.display_name?.message}>
                <Input autoComplete="name" placeholder="ชื่อของคุณ" {...form.register('display_name')} />
              </Field>
            ) : null}
            <Field label="อีเมล" error={form.formState.errors.email?.message}>
              <Input type="email" autoComplete="email" placeholder="you@example.com" {...form.register('email')} />
            </Field>
            <Field label="รหัสผ่าน" error={form.formState.errors.password?.message}>
              <Input type="password" autoComplete={registering ? 'new-password' : 'current-password'} placeholder="อย่างน้อย 12 ตัวอักษร" {...form.register('password')} />
            </Field>
            {message ? <p role="alert" className="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-800">{message}</p> : null}
            <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? 'กำลังดำเนินการ…' : registering ? 'สร้างบัญชี' : 'เข้าสู่ระบบ'}</Button>
          </form>
          <button className="mt-5 w-full text-sm font-medium text-mint-dark hover:underline" onClick={() => { setRegistering((value) => !value); mutation.reset() }}>
            {registering ? 'มีบัญชีแล้ว? เข้าสู่ระบบ' : 'ยังไม่มีบัญชี? สร้างบัญชีใหม่'}
          </button>
        </div>
      </section>
    </main>
  )
}

