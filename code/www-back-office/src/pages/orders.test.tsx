import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'

import { OrdersPage } from './orders'
import * as api from '@/lib/api'

vi.mock('@/lib/api', () => ({
  getOrders: vi.fn(),
  createOrderLabel: vi.fn(),
  markOrderShipped: vi.fn(),
}))

function order(overrides: Partial<api.OrderSummary>): api.OrderSummary {
  return {
    id: '1',
    name: '#1',
    processedAt: new Date().toISOString(),
    tags: [],
    financialStatus: 'PAID',
    fulfillmentStatus: 'UNFULFILLED',
    customer: { name: 'Alice', email: 'alice@test.fr' },
    itemsCount: 1,
    total: { amount: '39.90', currency: 'EUR' },
    orderType: 'one_off',
    box: { name: 'Box Crochet N1', theme: 'crochet', level: 1, count: 1 },
    ...overrides,
  }
}

const rows = [
  order({
    fulfillmentStatus: 'FULFILLED',
    trackingCode: 'TRK1',
    trackingUrl: 'https://track/1',
  }),
  order({
    id: '2',
    name: '#2',
    orderType: 'subscription',
    financialStatus: 'PAYMENT_FAILED',
    subscriptionStatus: 'past_due',
    customer: { name: 'Bob', email: 'bob@test.fr' },
  }),
  order({
    id: '3',
    name: '#3',
    orderType: 'subscription',
    subscriptionStatus: 'canceled',
    customer: { name: 'Carol', email: 'carol@test.fr' },
  }),
]

function renderPage() {
  return render(
    <MemoryRouter>
      <OrdersPage />
    </MemoryRouter>,
  )
}

beforeEach(() => {
  vi.mocked(api.getOrders).mockReset().mockResolvedValue(rows)
})

describe('OrdersPage', () => {
  it('shows type, customer email, box and the tracking link of a shipped order', async () => {
    renderPage()

    const alice = (await screen.findByText('alice@test.fr')).closest('tr')!
    expect(within(alice).getByText('Achat unique')).toBeInTheDocument()
    expect(within(alice).getByText('Box Crochet N1')).toBeInTheDocument()
    expect(within(alice).getByText('Expédiée')).toBeInTheDocument()
    expect(within(alice).getByRole('link', { name: /TRK1/ })).toHaveAttribute(
      'href',
      'https://track/1',
    )
  })

  it('shows "Paiement échoué" for a failed payment and "Annulé" for a cancelled subscription', async () => {
    renderPage()

    const bob = (await screen.findByText('bob@test.fr')).closest('tr')!
    expect(within(bob).getByText('Paiement échoué')).toBeInTheDocument()
    expect(within(bob).getByText('Abonnement')).toBeInTheDocument()

    const carol = screen.getByText('carol@test.fr').closest('tr')!
    expect(within(carol).getByText('Annulé')).toBeInTheDocument()
  })

  it('reloads from the API with the selected order type', async () => {
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('alice@test.fr')

    await user.click(screen.getByRole('button', { name: /^type$/i }))
    await user.click(await screen.findByRole('menuitem', { name: 'Abonnement' }))

    expect(api.getOrders).toHaveBeenLastCalledWith('subscription')
    expect(screen.getByRole('button', { name: 'Abonnement' })).toBeInTheDocument()
  })

  it('shows the first box name with a +N count for a multi-box order', async () => {
    vi.mocked(api.getOrders).mockResolvedValue([
      order({ box: { name: 'Box Crochet N1', theme: 'crochet', level: 1, count: 3 } }),
    ])
    renderPage()

    const row = (await screen.findByText('alice@test.fr')).closest('tr')!
    expect(within(row).getByText('+2')).toBeInTheDocument()
  })

  it('ignores a stale response when the type changes quickly', async () => {
    const user = userEvent.setup()
    let resolveFirst: (value: api.OrderSummary[]) => void = () => {}
    vi.mocked(api.getOrders)
      .mockReset()
      .mockImplementationOnce(() => new Promise((resolve) => (resolveFirst = resolve)))
      .mockResolvedValueOnce([rows[1]])
    renderPage()

    await user.click(screen.getByRole('button', { name: /^type$/i }))
    await user.click(await screen.findByRole('menuitem', { name: 'Abonnement' }))
    await screen.findByText('bob@test.fr')

    resolveFirst([rows[0]])
    await Promise.resolve()

    expect(screen.queryByText('alice@test.fr')).not.toBeInTheDocument()
    expect(screen.getByText('bob@test.fr')).toBeInTheDocument()
  })
})
