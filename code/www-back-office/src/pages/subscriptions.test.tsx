import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { SubscriptionsPage } from './subscriptions'
import * as api from '@/lib/api'

vi.mock('@/lib/api', () => ({
  getSubscriptions: vi.fn(),
}))

function subscription(overrides: Partial<api.Subscription>): api.Subscription {
  return {
    id: '1',
    status: 'active',
    mode: 'theme',
    theme: 'tricot',
    currentLevel: 2,
    currentPeriodEnd: '2026-12-20T00:00:00Z',
    createdAt: '2026-11-20T00:00:00Z',
    customer: { name: 'Alice', email: 'alice@test.fr' },
    plan: { name: 'Box + app', kind: 'box_app' },
    ...overrides,
  }
}

const rows = [
  subscription({}),
  subscription({
    id: '2',
    mode: 'discovery',
    theme: null,
    currentLevel: null,
    customer: { name: 'Bob', email: 'bob@test.fr' },
  }),
  subscription({
    id: '3',
    status: 'past_due',
    customer: { name: 'Carol', email: 'carol@test.fr' },
  }),
  subscription({
    id: '4',
    status: 'canceled',
    customer: { name: 'Dave', email: 'dave@test.fr' },
  }),
]

beforeEach(() => {
  vi.mocked(api.getSubscriptions).mockReset().mockResolvedValue(rows)
})

describe('SubscriptionsPage', () => {
  it('shows theme and level for a themed subscriber and "Découverte" without level otherwise', async () => {
    render(<SubscriptionsPage />)

    const alice = (await screen.findByText('alice@test.fr')).closest('tr')!
    expect(within(alice).getByText('Tricot')).toBeInTheDocument()
    expect(within(alice).getByText('Niveau 2')).toBeInTheDocument()

    const bob = screen.getByText('bob@test.fr').closest('tr')!
    expect(within(bob).getByText('Découverte')).toBeInTheDocument()
    expect(within(bob).queryByText(/^Niveau/)).not.toBeInTheDocument()
  })

  it('shows failed-payment and cancelled statuses clearly', async () => {
    render(<SubscriptionsPage />)

    const carol = (await screen.findByText('carol@test.fr')).closest('tr')!
    expect(within(carol).getByText('Paiement échoué')).toBeInTheDocument()

    const dave = screen.getByText('dave@test.fr').closest('tr')!
    expect(within(dave).getByText('Annulé')).toBeInTheDocument()
  })

  it('filters by the cancelled chip', async () => {
    const user = userEvent.setup()
    render(<SubscriptionsPage />)
    await screen.findByText('alice@test.fr')

    await user.click(screen.getByRole('button', { name: /annulés/i }))

    expect(screen.getByText('dave@test.fr')).toBeInTheDocument()
    expect(screen.queryByText('alice@test.fr')).not.toBeInTheDocument()
  })

  it('displays the error when loading fails', async () => {
    vi.mocked(api.getSubscriptions).mockRejectedValue(new Error('boom'))
    render(<SubscriptionsPage />)
    await waitFor(() => expect(screen.getByText('boom')).toBeInTheDocument())
  })
})
