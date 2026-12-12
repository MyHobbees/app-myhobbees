import { apiFetch } from '@/lib/api'

export type ModerationAuthor = {
  id: number
  username: string
  displayName: string
  suspendedUntil: string | null
}

export type ModerationContent = {
  targetType: 'topic' | 'comment'
  targetId: number
  topicId: number
  title: string | null
  body: string
  status: 'visible' | 'hidden' | 'deleted'
  createdAt: string
  restorable: boolean
  author: ModerationAuthor
}

export type ModerationReportGroup = ModerationContent & {
  reportCount: number
  reasons: { reason: string; count: number }[]
  firstReportedAt: string
  lastReportedAt: string
}

export type ModerationActionType =
  | 'hide'
  | 'delete'
  | 'restore'
  | 'dismiss_reports'
  | 'suspend'
  | 'unsuspend'

export type ModerationTargetType = 'topic' | 'comment' | 'user'

export type ModerationAction = {
  id: number
  adminId: number | null
  adminEmail: string | null
  action: ModerationActionType
  targetType: ModerationTargetType
  targetId: number
  reason: string | null
  createdAt: string
}

export type ModerationUserHistory = {
  user: ModerationAuthor & { email: string; createdAt: string }
  content: ModerationContent[]
  reports: {
    id: number
    targetType: 'topic' | 'comment'
    targetId: number
    reason: string
    details: string | null
    status: 'open' | 'actioned' | 'dismissed'
    createdAt: string
  }[]
  sanctions: ModerationAction[]
}

export function getModerationReports(status: 'open' | 'actioned' | 'dismissed' = 'open') {
  return apiFetch<{ items: ModerationReportGroup[]; openCount: number }>(
    `/v1/moderation/reports?status=${status}`,
  )
}

export function getModerationFeed() {
  return apiFetch<{ items: ModerationContent[] }>('/v1/moderation/feed')
}

export function getModerationTopic(id: number) {
  return apiFetch<{ topic: ModerationContent; comments: ModerationContent[] }>(
    `/v1/moderation/topics/${id}`,
  )
}

export function getModerationUser(id: number) {
  return apiFetch<ModerationUserHistory>(`/v1/moderation/users/${id}`)
}

export function getModerationActions() {
  return apiFetch<{ items: ModerationAction[] }>('/v1/moderation/actions')
}

export function applyModerationAction(input: {
  action: ModerationActionType
  targetType: ModerationTargetType
  targetId: number
  reason: string
  days?: number
}) {
  return apiFetch<ModerationAction>('/v1/moderation/actions', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}
