export type User = {
  id: string
  email: string
  display_name: string
  timezone: string
  language: string
  default_currency: string
  date_format: string
  created_at: string
}

export type Account = {
  id: string
  name: string
  type: string
  balance_side: 'asset' | 'liability'
  currency_code: string
  opening_balance: string
  calculated_balance: string
  opening_date: string
  institution?: string
  account_identifier_masked?: string
  notes?: string
  is_archived: boolean
  created_at: string
}

export type TransactionSplit = { id: string; category_id: string; amount: string; notes?: string }

export type Category = {
  id: string
  parent_id?: string
  kind: 'income' | 'expense' | 'both'
  name: string
  icon?: string
  group?: string
  is_builtin: boolean
  is_archived: boolean
}

export type DashboardCurrency = {
  currency_code: string
  total_assets: string
  total_liabilities: string
  net_worth: string
  cash_available: string
  income: string
  gross_expenses: string
  refunds: string
  net_expenses: string
  savings: string
  savings_rate_percent?: string
}

export type Dashboard = { period_start: string; period_end: string; currencies: DashboardCurrency[] }

export type Budget = { id: string; name: string; budget_amount: string; currency_code: string; period_type: string; start_date: string; end_date: string; rollover_mode: string }
export type Goal = { id: string; name: string; goal_type: string; target_amount: string; current_amount: string; currency_code: string; target_date?: string; status: string }
export type Bill = { id: string; name: string; amount: string; currency_code: string; due_date: string; status: string; autopay: boolean }
export type Subscription = { id: string; provider: string; plan?: string; amount: string; currency_code: string; billing_cycle: string; next_billing_date?: string; status: string }
export type Debt = { id: string; name: string; debt_type: string; original_principal: string; remaining_balance: string; currency_code: string; interest_rate?: string; status: string }
export type Asset = { id: string; name: string; category: string; current_estimated_value: string; currency_code: string; valuation_date: string; valuation_source: string }
export type Security = { id: string; symbol: string; name: string; asset_type: string; currency_code: string }
export type Holding = { security_id: string; symbol: string; name: string; quantity: string; cost_basis: string; average_cost: string; currency_code: string; realized_gain: string; current_price?: string; current_value?: string; price_timestamp?: string; price_source?: string }
export type ImportRow = { row_number: number; decision: 'valid' | 'invalid'; error_code?: string; raw: Record<string, string> }
export type ImportPreview = { import: { id: string; file_name: string; status: string; total_count: number; valid_count: number; invalid_count: number }; rows: ImportRow[] }

export type Transaction = {
  id: string
  account_id: string
  type: 'income' | 'expense' | 'transfer' | 'refund' | 'adjustment'
  amount: string
  currency_code: string
  category_id?: string
  transaction_date: string
  posted_at?: string
  description: string
  notes?: string
  reference?: string
  status: 'pending' | 'posted' | 'void'
  source: string
  splits?: TransactionSplit[]
}

type Envelope<T> = { data: T; meta?: Record<string, unknown> }
type ErrorEnvelope = { error?: { code?: string; message?: string; request_id?: string } }

export class APIError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly requestID = '',
  ) {
    super(message)
  }
}

function csrfToken(): string {
  const item = document.cookie.split('; ').find((cookie) => cookie.startsWith('pf_csrf='))
  return item ? decodeURIComponent(item.split('=').slice(1).join('=')) : ''
}

async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  const csrf = csrfToken()
  if (csrf && init.method && !['GET', 'HEAD', 'OPTIONS'].includes(init.method)) {
    headers.set('X-CSRF-Token', csrf)
  }
  const response = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'include' })
  if (response.status === 401 && retry && !path.startsWith('/auth/')) {
    const refreshed = await fetch('/api/v1/auth/refresh', {
      method: 'POST',
      credentials: 'include',
      headers: csrf ? { 'X-CSRF-Token': csrf } : {},
    })
    if (refreshed.ok) return request<T>(path, init, false)
  }
  if (!response.ok) {
    let payload: ErrorEnvelope = {}
    try {
      payload = (await response.json()) as ErrorEnvelope
    } catch {
      // Safe fallback below intentionally ignores malformed upstream bodies.
    }
    throw new APIError(
      response.status,
      payload.error?.code ?? 'REQUEST_FAILED',
      payload.error?.message ?? 'Unable to complete the request',
      payload.error?.request_id,
    )
  }
  if (response.status === 204) return undefined as T
  const payload = (await response.json()) as Envelope<T>
  return payload.data
}

export const api = {
  profile: () => request<{ user: User }>('/profile'),
  login: (input: { email: string; password: string }) =>
    request<{ user: User }>('/auth/login', { method: 'POST', body: JSON.stringify(input) }, false),
  register: (input: { email: string; password: string; display_name: string }) =>
    request<{ user: User }>('/auth/register', { method: 'POST', body: JSON.stringify(input) }, false),
  logout: () => request<void>('/auth/logout', { method: 'POST' }, false),
  accounts: () => request<{ accounts: Account[] }>('/accounts'),
	categories: () => request<{ categories: Category[] }>('/categories'),
  createAccount: (input: Record<string, string>) =>
    request<{ account: Account }>('/accounts', { method: 'POST', body: JSON.stringify(input) }),
  transactions: (limit = 50) => request<{ transactions: Transaction[] }>(`/transactions?limit=${limit}`),
  createTransaction: (input: Record<string, unknown>) =>
    request<{ transaction: Transaction }>('/transactions', {
      method: 'POST',
      headers: { 'Idempotency-Key': crypto.randomUUID() },
      body: JSON.stringify(input),
    }),
  createTransfer: (input: Record<string, unknown>) =>
    request<{ transaction: Transaction }>('/transactions/transfers', {
      method: 'POST',
      headers: { 'Idempotency-Key': crypto.randomUUID() },
      body: JSON.stringify(input),
    }),
  dashboard: () => request<{ dashboard: Dashboard }>('/reports/dashboard'),
  budgets: () => request<{ budgets: Budget[] }>('/budgets'),
  goals: () => request<{ goals: Goal[] }>('/goals'),
  bills: () => request<{ bills: Bill[] }>('/bills'),
  subscriptions: () => request<{ subscriptions: Subscription[] }>('/subscriptions'),
  debts: () => request<{ debts: Debt[] }>('/debts'),
  assets: () => request<{ assets: Asset[] }>('/assets'),
  createPlanning: (resource: 'budgets' | 'goals' | 'bills' | 'subscriptions' | 'debts' | 'assets', input: Record<string, unknown>) =>
    request<Record<string, unknown>>(`/${resource}`, { method: 'POST', body: JSON.stringify(input) }),
  securities: () => request<{ securities: Security[] }>('/portfolio/securities'),
  holdings: () => request<{ holdings: Holding[] }>('/portfolio/holdings'),
  createSecurity: (input: Record<string, unknown>) => request<{ security: Security }>('/portfolio/securities', { method: 'POST', body: JSON.stringify(input) }),
  createPortfolioEvent: (input: Record<string, unknown>) => request<Record<string, unknown>>('/portfolio/events', { method: 'POST', body: JSON.stringify(input) }),
  setSecurityPrice: (securityID: string, input: Record<string, unknown>) => request<Record<string, unknown>>(`/portfolio/securities/${securityID}/prices`, { method: 'POST', body: JSON.stringify(input) }),
  previewCSV: (form: FormData) => request<{ preview: ImportPreview }>('/imports/csv', { method: 'POST', body: form }),
  confirmImport: (id: string) => request<Record<string, unknown>>(`/imports/${id}/confirm`, { method: 'POST' }),
}
