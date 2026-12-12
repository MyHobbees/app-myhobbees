import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { ModerationPage } from './moderation'
import * as api from '@/lib/moderation-api'
import { useModerationStore } from '@/stores/moderation'

vi.mock('@/lib/moderation-api', () => ({
  getModerationReports: vi.fn(),
  getModerationFeed: vi.fn(),
  getModerationActions: vi.fn(),
  getModerationTopic: vi.fn(),
  getModerationUser: vi.fn(),
  applyModerationAction: vi.fn(),
}))

const author = { id: 7, username: 'lea', displayName: 'Léa', suspendedUntil: null }

const topic: api.ModerationContent = {
  targetType: 'topic',
  targetId: 12,
  topicId: 12,
  title: 'Mon tricot',
  body: 'Regardez ça',
  status: 'visible',
  createdAt: '2026-12-01T10:00:00Z',
  author,
}

const report: api.ModerationReportGroup = {
  ...topic,
  reportCount: 3,
  reasons: [
    { reason: 'spam', count: 2 },
    { reason: 'harassment', count: 1 },
  ],
  firstReportedAt: '2026-12-01T11:00:00Z',
  lastReportedAt: '2026-12-02T11:00:00Z',
}

const historyEntry: api.ModerationAction = {
  id: 1,
  adminId: 1,
  adminEmail: 'admin@myhobbees.fr',
  action: 'hide',
  targetType: 'topic',
  targetId: 9,
  reason: 'Spam avéré',
  createdAt: '2026-12-03T10:00:00Z',
}

beforeEach(() => {
  useModerationStore.setState({ openCount: null })
  vi.mocked(api.getModerationReports)
    .mockReset()
    .mockResolvedValue({ items: [report], openCount: 1 })
  vi.mocked(api.getModerationFeed).mockReset().mockResolvedValue({ items: [] })
  vi.mocked(api.getModerationActions)
    .mockReset()
    .mockResolvedValue({ items: [historyEntry] })
  vi.mocked(api.getModerationTopic)
    .mockReset()
    .mockResolvedValue({ topic, comments: [] })
  vi.mocked(api.getModerationUser).mockReset().mockResolvedValue({
    user: { ...author, email: 'lea@test.fr', createdAt: '2026-11-01T00:00:00Z' },
    content: [topic],
    reports: [],
    sanctions: [],
  })
  vi.mocked(api.applyModerationAction).mockReset()
})

describe('ModerationPage', () => {
  it('lists reported content with its report count and reasons and updates the open counter', async () => {
    render(<ModerationPage />)

    expect(await screen.findByText('Mon tricot')).toBeInTheDocument()
    expect(screen.getByText(/3 \(Spam x2, Harcèlement x1\)/)).toBeInTheDocument()
    await waitFor(() => expect(useModerationStore.getState().openCount).toBe(1))
  })

  it('hides a reported topic with a reason and refreshes the queue', async () => {
    const user = userEvent.setup()
    vi.mocked(api.applyModerationAction).mockResolvedValue({
      ...historyEntry,
      targetId: 12,
    })
    render(<ModerationPage />)

    await user.click(await screen.findByText('Mon tricot'))
    const hide = await screen.findByRole('button', { name: /^masquer$/i })
    expect(hide).toBeDisabled()

    await user.type(screen.getByLabelText(/^motif$/i), 'Spam avéré')
    await user.click(hide)

    await waitFor(() =>
      expect(api.applyModerationAction).toHaveBeenCalledWith({
        action: 'hide',
        targetType: 'topic',
        targetId: 12,
        reason: 'Spam avéré',
      }),
    )
    await waitFor(() => expect(api.getModerationReports).toHaveBeenCalledTimes(2))
  })

  it('suspends the author for the chosen number of days', async () => {
    const user = userEvent.setup()
    vi.mocked(api.applyModerationAction).mockResolvedValue({
      ...historyEntry,
      action: 'suspend',
      targetType: 'user',
      targetId: 7,
    })
    render(<ModerationPage />)

    await user.click(await screen.findByText('Mon tricot'))
    await user.type(await screen.findByLabelText(/^motif$/i), 'Harcèlement')
    const days = screen.getByLabelText(/jours/i)
    await user.clear(days)
    await user.type(days, '7')
    await user.click(screen.getByRole('button', { name: /suspendre l'auteur/i }))

    await waitFor(() =>
      expect(api.applyModerationAction).toHaveBeenCalledWith({
        action: 'suspend',
        targetType: 'user',
        targetId: 7,
        reason: 'Harcèlement',
        days: 7,
      }),
    )
  })

  it('shows the server error when an action fails', async () => {
    const user = userEvent.setup()
    vi.mocked(api.applyModerationAction).mockRejectedValue(
      new Error('Contenu déjà dans cet état'),
    )
    render(<ModerationPage />)

    await user.click(await screen.findByText('Mon tricot'))
    await user.type(await screen.findByLabelText(/^motif$/i), 'x')
    await user.click(screen.getByRole('button', { name: /^masquer$/i }))

    expect(await screen.findByText('Contenu déjà dans cet état')).toBeInTheDocument()
  })

  it('shows the moderation history with the admin and the reason', async () => {
    const user = userEvent.setup()
    render(<ModerationPage />)

    await user.click(screen.getByRole('tab', { name: /historique/i }))

    expect(await screen.findByText('admin@myhobbees.fr')).toBeInTheDocument()
    expect(screen.getByText('Spam avéré')).toBeInTheDocument()
    expect(screen.getByText('Masquage')).toBeInTheDocument()
  })
})
