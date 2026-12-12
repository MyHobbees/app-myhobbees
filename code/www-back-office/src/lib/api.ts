import { useAuthStore } from '@/stores/auth'

export const baseUrl = import.meta.env.VITE_API_URL ?? ''

export class UnauthorizedError extends Error {
  constructor() {
    super('Session expirée')
  }
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const { token, logout } = useAuthStore.getState()
  const headers = new Headers(init.headers)
  headers.set('Content-Type', 'application/json')
  if (token) headers.set('Authorization', `Bearer ${token}`)

  const res = await fetch(`${baseUrl}${path}`, { ...init, headers })
  if (res.status === 401 && token) {
    logout()
    throw new UnauthorizedError()
  }

  const body = await res.json().catch(() => null)
  if (!res.ok) {
    throw new Error(body?.error ?? `Requête échouée (${res.status})`)
  }
  return body as T
}

export function login(email: string, password: string) {
  return apiFetch<{ token: string; email: string; isSuperAdmin: boolean }>('/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
}

export type Money = { amount: string; currency: string }

export type CustomerSummary = {
  id: string
  name: string
  email?: string
  createdAt: string
  ordersCount: number
  amountSpent: Money
}

export type CustomerDetail = CustomerSummary & {
  address?: {
    line1?: string
    line2?: string
    zip?: string
    city?: string
    country?: string
  }
  orders: {
    id: string
    name: string
    processedAt: string
    financialStatus?: string
    fulfillmentStatus: string
    total: Money
    tags: string[]
  }[]
}

export const boxThemes = [
  'crochet',
  'tricot',
  'broderie',
  'macrame',
  'couture',
  'peinture',
] as const
export type BoxTheme = (typeof boxThemes)[number]

export type BoxPlan = {
  id: number
  theme: BoxTheme
  level: number
  name: string
  slug: string
  description: string | null
  price_cents: number
  active: boolean
  created_at: string
  updated_at: string
}

export type BoxPlanInput = {
  theme: BoxTheme
  level: number
  name: string
  description: string | null
  price_cents: number
  active: boolean
}

export function getBoxPlans() {
  return apiFetch<BoxPlan[]>('/v1/box-plans')
}

export function createBoxPlan(input: BoxPlanInput) {
  return apiFetch<BoxPlan>('/v1/box-plans', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export function updateBoxPlan(id: number, input: BoxPlanInput) {
  return apiFetch<BoxPlan>(`/v1/box-plans/${id}`, {
    method: 'PUT',
    body: JSON.stringify(input),
  })
}

export type BoxRatingsSummary = {
  count: number
  average: number | null
  distribution: Record<'1' | '2' | '3' | '4' | '5', number>
  comments: {
    stars: number
    comment: string
    created_at: string
    updated_at: string
  }[]
}

export function getBoxRatings(id: number) {
  return apiFetch<BoxRatingsSummary>(`/v1/box-plans/${id}/ratings`)
}

export type SubscriptionKind = 'box' | 'box_app' | 'app_only'

export type SubscriptionPlan = {
  id: number
  name: string
  kind: SubscriptionKind
  frequency: 'monthly'
  price_cents: number
  active: boolean
  created_at: string
  updated_at: string
}

export type SubscriptionPlanInput = {
  name: string
  kind: SubscriptionKind
  frequency: 'monthly'
  price_cents: number
  active: boolean
}

export function getSubscriptionPlans() {
  return apiFetch<SubscriptionPlan[]>('/v1/subscription-plans')
}

export function createSubscriptionPlan(input: SubscriptionPlanInput) {
  return apiFetch<SubscriptionPlan>('/v1/subscription-plans', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export function updateSubscriptionPlan(id: number, input: SubscriptionPlanInput) {
  return apiFetch<SubscriptionPlan>(`/v1/subscription-plans/${id}`, {
    method: 'PUT',
    body: JSON.stringify(input),
  })
}

export type OrderSummary = {
  id: string
  name: string
  processedAt: string
  tags: string[]
  financialStatus?: string
  fulfillmentStatus: string
  customer?: { name: string; email?: string }
  itemsCount: number
  total: Money
  orderType: 'one_off' | 'subscription'
  subscriptionStatus?: string
  box?: { name: string; theme: string; level: number; count: number }
  shippedAt?: string
  trackingCode?: string
  trackingUrl?: string
  labelUrl?: string
}

export type OrderDetail = OrderSummary & {
  labelStatus?: 'none' | 'pending' | 'created'
  labelError?: string
  contractId?: string
  paymentGateways: string[]
  customerId?: string
  customerOrders?: number
  address?: {
    line1?: string
    line2?: string
    zip?: string
    city?: string
    country?: string
    phone?: string
  }
  subtotal: Money
  shippingTotal: Money
  taxTotal: Money
  lineItems: {
    title: string
    quantity: number
    unitPrice: Money
  }[]
  fulfillments: {
    createdAt: string
    trackingNumber?: string
    trackingCompany?: string
  }[]
}

export type DayPoint = {
  date: string
  subscription: number
  oneOff: number
}

export type TopProduct = {
  title: string
  quantity: number
  revenue: number
}

export type Analytics = {
  currency: string
  revenue: number
  orders: number
  averageOrder: number
  subscriptionRevenue: number
  oneOffRevenue: number
  activeSubscriptions: number
  revenueByDay: DayPoint[]
  topProducts: TopProduct[]
}

export function getAnalytics(days: number) {
  return apiFetch<Analytics>(`/v1/analytics/sales?days=${days}`)
}

export function getOrders(type?: OrderSummary['orderType']) {
  return apiFetch<OrderSummary[]>(type ? `/v1/orders?type=${type}` : '/v1/orders')
}

export type Subscription = {
  id: string
  status: string
  mode: 'discovery' | 'theme'
  theme: string | null
  currentLevel: number | null
  currentPeriodEnd: string
  createdAt: string
  customer: { name: string; email: string }
  plan: { name: string; kind: 'box' | 'box_app' | 'app_only' }
}

export function getSubscriptions(status?: string) {
  return apiFetch<Subscription[]>(
    status ? `/v1/subscriptions?status=${encodeURIComponent(status)}` : '/v1/subscriptions',
  )
}

export function getOrder(id: string) {
  return apiFetch<OrderDetail>(`/v1/orders/${id}`)
}

export type OrderLabel = {
  ok: boolean
  labelUrl: string
  trackingCode: string
  trackingUrl: string
}

export function createOrderLabel(id: string) {
  return apiFetch<OrderLabel>(`/v1/orders/${id}/label`, {
    method: 'POST',
  })
}

export function markOrderShipped(id: string) {
  return apiFetch<{ ok: boolean }>(`/v1/orders/${id}/shipped`, {
    method: 'POST',
  })
}

export function getCustomers() {
  return apiFetch<CustomerSummary[]>('/v1/customers')
}

export function getCustomer(id: string) {
  return apiFetch<CustomerDetail>(`/v1/customers/${id}`)
}

export type Lead = {
  id: number
  email: string
  activities: string[]
  acquisitionChannel: string
  subscriptionInterest: string
  /**
   * Read-side normalization of subscriptionInterest onto the 3 real offer
   * slugs ('box-creative' | 'box-app' | 'app-only'), or 'other'. The API
   * computes this because www-shop's "Me prévenir" form currently posts the
   * offer's display label instead of its stable slug — see
   * aidd_docs/tasks/.../review.md finding 4. subscriptionInterest itself is
   * left untouched (raw, as submitted).
   */
  subscriptionOfferSlug: string
  utmSource?: string
  utmMedium?: string
  utmCampaign?: string
  referrer?: string
  createdAt: string
}

export function getLeads() {
  return apiFetch<Lead[]>('/v1/leads')
}

export function seedLeads(count: number) {
  return apiFetch<{ created: number }>(`/v1/leads/seed?count=${count}`, {
    method: 'POST',
  })
}

export function cleanupSeedLeads() {
  return apiFetch<{ deleted: number }>('/v1/leads/seed', { method: 'DELETE' })
}

export type SeedAppContentResult = {
  tutorials: number
  steps: number
  materials: number
  videoAssets: number
  topics: number
  comments: number
  videoKey: string
  progressTutorials: number
  notifications: number
  ratings: number
  user?: {
    email: string
    box: string
    hasAccess: boolean
    accessReason: string
  }
}

export function seedAppContent(params: { email?: string; videoKey?: string }) {
  const query = new URLSearchParams()
  if (params.email) query.set('email', params.email)
  if (params.videoKey) query.set('videoKey', params.videoKey)
  const suffix = query.toString() ? `?${query.toString()}` : ''
  return apiFetch<SeedAppContentResult>(`/v1/app-content/seed${suffix}`, {
    method: 'POST',
  })
}

export function cleanupSeedAppContent() {
  return apiFetch<Record<string, number>>('/v1/app-content/seed', {
    method: 'DELETE',
  })
}

export type Admin = {
  id: number
  email: string
  isSuperAdmin: boolean
  createdAt: string
}

export function getAdmins() {
  return apiFetch<Admin[]>('/v1/admins')
}

export function createAdmin(email: string, isSuperAdmin: boolean) {
  return apiFetch<{ admin: Admin; shareToken: string }>('/v1/admins', {
    method: 'POST',
    body: JSON.stringify({ email, isSuperAdmin }),
  })
}

export type CredentialShare = { email: string; password: string }

// getCredentialShare deliberately uses fetch directly, not apiFetch:
// POST /v1/credential-shares is public (no Bearer token exists for
// whoever just opened the link, and none should be sent), and a 401 there
// must never trigger apiFetch's logout-on-401 side effect against an
// unrelated, possibly absent, back-office session.
//
// The token travels in the JSON body, not the URL: the API route is a
// POST, not a GET with the token in the path, specifically so the token
// never lands in server access logs, browser history, or a Referer
// header (see code/api/internal/routes/credential_shares.go).
export async function getCredentialShare(token: string): Promise<CredentialShare> {
  const res = await fetch(`${baseUrl}/v1/credential-shares`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ token }),
  })
  if (!res.ok) {
    throw new Error('Ce lien est invalide, expiré ou a déjà été utilisé')
  }
  return res.json() as Promise<CredentialShare>
}

export type CheckoutSetting = { checkout_enabled: boolean }

export function getCheckoutSetting() {
  return apiFetch<CheckoutSetting>('/v1/settings/public')
}

export function setCheckoutEnabled(enabled: boolean) {
  return apiFetch<CheckoutSetting>('/v1/settings/checkout', {
    method: 'PUT',
    body: JSON.stringify({ checkout_enabled: enabled }),
  })
}

export function deleteAdmin(id: number) {
  return apiFetch<void>(`/v1/admins/${id}`, { method: 'DELETE' })
}

export type PostHogDayCount = { date: string; count: number }
export type PostHogEventCount = { event: string; count: number }
export type PostHogOfferCount = { offer: string; count: number }

export type PostHogOverview = {
  days: number
  visitors: number
  ctaClicks: number
  offerClicks: number
  waitlistSignups: number
  /**
   * Same leads-table count used as visitorToEmailRate's numerator. Use this
   * (not waitlistSignups) for any "Inscriptions" figure shown next to the
   * rate, so the two never contradict each other on screen — see
   * aidd_docs/tasks/.../review.md finding 3.
   */
  emailSignups: number
  appClicks: number
  visitorToEmailRate: number
  ctaToEmailRate: number
  pageviewsByDay: PostHogDayCount[]
  eventCounts: PostHogEventCount[]
  offerClicksByOffer: PostHogOfferCount[]
}

export function getPostHogOverview(days: number) {
  return apiFetch<PostHogOverview>(`/v1/analytics/posthog/overview?days=${days}`)
}

export type StagingStatus = {
  connected: boolean
  status?: string
  error?: string
}

export async function getStagingStatus(): Promise<StagingStatus> {
  try {
    return await apiFetch<StagingStatus>('/v1/infra/staging/status')
  } catch (err) {
    if (err instanceof UnauthorizedError) throw err
    return {
      connected: false,
      error: err instanceof Error ? err.message : 'Erreur inconnue',
    }
  }
}

export function startStaging() {
  return apiFetch<{ status: string }>('/v1/infra/staging/start', { method: 'POST' })
}

export function migrateStaging() {
  return apiFetch<{ status: string }>('/v1/infra/staging/migrate', { method: 'POST' })
}

export type PromoCode = {
  id: string
  code: string
  active: boolean
  percent_off: number | null
  amount_off_cents: number | null
  max_redemptions: number | null
  times_redeemed: number
  expires_at: string | null
  created_at: string
}

export type PromoCodeInput = {
  code: string
  percent_off?: number
  amount_off_cents?: number
  max_redemptions?: number
  expires_at?: string
}

export function getPromoCodes() {
  return apiFetch<PromoCode[]>('/v1/promo-codes')
}

export function createPromoCode(input: PromoCodeInput) {
  return apiFetch<PromoCode>('/v1/promo-codes', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export function disablePromoCode(id: string) {
  return apiFetch<PromoCode>(`/v1/promo-codes/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

// --- App users (support) ---

export type AppUserStatus = 'pending_activation' | 'active' | 'disabled'

export type AppUserSummary = {
  id: string
  email: string
  username: string
  displayName: string
  status: AppUserStatus
  lastLoginAt: string | null
  createdAt: string
}

export type AppUserDetail = AppUserSummary & {
  activatedAt: string | null
  catalogueAccess: {
    hasAccess: boolean
    accessUntil: string | null
    reason: 'subscription' | 'one_off' | 'none'
  }
  subscriptions: { status: string; currentPeriodEnd: string }[]
  progress: {
    points: number
    levelInfo: { level: number }
    tutorialsStarted: number
    tutorialsCompleted: number
    badges: number
  }
  suspendedUntil: string | null
  sanctions: { action: string; reason: string | null; createdAt: string }[]
}

export function getAppUsers(q: string) {
  return apiFetch<AppUserSummary[]>(`/v1/app-users?q=${encodeURIComponent(q)}`)
}

export function getAppUser(id: string) {
  return apiFetch<AppUserDetail>(`/v1/app-users/${id}`)
}

export function resendAppUserAccess(id: string) {
  return apiFetch<{ sent: boolean }>(`/v1/app-users/${id}/resend-access`, {
    method: 'POST',
  })
}

export function disableAppUser(id: string) {
  return apiFetch<{ id: string; status: AppUserStatus }>(`/v1/app-users/${id}/disable`, {
    method: 'POST',
  })
}

export function enableAppUser(id: string) {
  return apiFetch<{ id: string; status: AppUserStatus }>(`/v1/app-users/${id}/enable`, {
    method: 'POST',
  })
}


export type VideoAssetStatus = 'uploading' | 'ready' | 'failed'

export type VideoAsset = {
  id: number
  status: VideoAssetStatus
  sizeBytes: number | null
  createdAt: string
}

export type VideoUpload =
  | { mode: 'single'; url: string; expiresAt: string }
  | {
      mode: 'multipart'
      uploadId: string
      partSize: number
      partCount: number
      expiresAt: string
    }

export type VideoPart = { partNumber: number; etag: string }

export function createVideoAsset(input: {
  filename: string
  contentType: string
  sizeBytes: number
}) {
  return apiFetch<{ asset: VideoAsset; upload: VideoUpload }>('/v1/video-assets', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export function completeVideoAsset(
  id: number,
  multipart?: { uploadId: string; parts: VideoPart[] },
) {
  return apiFetch<VideoAsset>(`/v1/video-assets/${id}/complete`, {
    method: 'POST',
    body: JSON.stringify(multipart ?? {}),
  })
}

export function getVideoPartUrl(id: number, uploadId: string, partNumber: number) {
  return apiFetch<{ url: string; expiresAt: string }>(`/v1/video-assets/${id}/parts`, {
    method: 'POST',
    body: JSON.stringify({ uploadId, partNumber }),
  })
}

export function failVideoAsset(id: number, uploadId?: string) {
  return apiFetch<VideoAsset>(`/v1/video-assets/${id}/fail`, {
    method: 'POST',
    body: JSON.stringify(uploadId ? { uploadId } : {}),
  })
}

export function getVideoPreviewUrl(id: number) {
  return apiFetch<{ url: string; expiresAt: string }>(`/v1/video-assets/${id}/preview-url`)
}

export function putToPresignedUrl(
  url: string,
  body: Blob,
  onProgress: (loaded: number) => void,
) {
  return new Promise<{ etag: string | null }>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    xhr.upload.onprogress = (e) => onProgress(e.loaded)
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve({ etag: xhr.getResponseHeader('ETag') })
      } else {
        reject(new Error(`Envoi refusé (${xhr.status})`))
      }
    }
    xhr.onerror = () => reject(new Error('Connexion perdue pendant l’envoi'))
    xhr.send(body)
  })
}

export type VideoAssetListItem = {
  id: number
  status: VideoAssetStatus
  filename: string
  sizeBytes: number | null
  createdAt: string
}

export function getVideoAssets(status?: VideoAssetStatus) {
  const query = status ? `?status=${status}` : ''
  return apiFetch<VideoAssetListItem[]>(`/v1/video-assets${query}`)
}

export type TutorialStep = {
  id: number
  position: number
  title: string
  description: string | null
  videoStartSec: number | null
}

export type TutorialMaterial = {
  id: number
  position: number
  label: string
}

export type Tutorial = {
  id: number
  boxPlanId: number
  position: number
  title: string
  slug: string
  description: string | null
  durationSec: number | null
  xp: number
  videoAssetId: number | null
  videoStatus: VideoAssetStatus | null
  status: 'draft' | 'published'
  publishedAt: string | null
  steps: TutorialStep[]
  materials: TutorialMaterial[]
}

export type TutorialInput = {
  title: string
  description: string | null
  durationSec: number | null
  xp: number
  videoAssetId: number | null
  steps: {
    id?: number
    title: string
    description: string | null
    videoStartSec: number | null
  }[]
  materials: { label: string }[]
}

export function getBoxTutorials(boxPlanId: number) {
  return apiFetch<Tutorial[]>(`/v1/box-plans/${boxPlanId}/tutorials`)
}

export function createTutorial(boxPlanId: number, input: TutorialInput) {
  return apiFetch<Tutorial>('/v1/tutorials', {
    method: 'POST',
    body: JSON.stringify({ ...input, boxPlanId }),
  })
}

export function updateTutorial(id: number, input: TutorialInput) {
  return apiFetch<Tutorial>(`/v1/tutorials/${id}`, {
    method: 'PUT',
    body: JSON.stringify(input),
  })
}

export function deleteTutorial(id: number) {
  return apiFetch<null>(`/v1/tutorials/${id}`, { method: 'DELETE' })
}

export function publishTutorial(id: number) {
  return apiFetch<Tutorial>(`/v1/tutorials/${id}/publish`, { method: 'POST' })
}

export function unpublishTutorial(id: number) {
  return apiFetch<Tutorial>(`/v1/tutorials/${id}/unpublish`, { method: 'POST' })
}

export function reorderBoxTutorials(boxPlanId: number, ids: number[]) {
  return apiFetch<Tutorial[]>(`/v1/box-plans/${boxPlanId}/tutorials/order`, {
    method: 'PUT',
    body: JSON.stringify({ ids }),
  })
}
