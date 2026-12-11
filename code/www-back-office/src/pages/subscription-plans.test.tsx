import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { SubscriptionPlansPage } from './subscription-plans'
import * as api from '@/lib/api'

vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  getSubscriptionPlans: vi.fn(),
  createSubscriptionPlan: vi.fn(),
  updateSubscriptionPlan: vi.fn(),
}))

const existing: api.SubscriptionPlan = {
  id: 1,
  name: 'Abonnement box',
  kind: 'box_app',
  frequency: 'monthly',
  price_cents: 3490,
  active: true,
  created_at: '2026-11-01T00:00:00Z',
  updated_at: '2026-11-01T00:00:00Z',
}

beforeEach(() => {
  vi.mocked(api.getSubscriptionPlans).mockReset().mockResolvedValue([existing])
  vi.mocked(api.createSubscriptionPlan).mockReset()
  vi.mocked(api.updateSubscriptionPlan).mockReset()
})

describe('SubscriptionPlansPage', () => {
  it('edits the price and sends it in cents', async () => {
    const user = userEvent.setup()
    vi.mocked(api.updateSubscriptionPlan).mockResolvedValue({
      ...existing,
      price_cents: 3990,
    })
    render(<SubscriptionPlansPage />)
    await waitFor(() =>
      expect(screen.getByText('Abonnement box')).toBeInTheDocument(),
    )

    await user.click(screen.getByRole('button', { name: /modifier abonnement box/i }))
    const price = screen.getByLabelText(/prix/i)
    await user.clear(price)
    await user.type(price, '39,90')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    await waitFor(() =>
      expect(api.updateSubscriptionPlan).toHaveBeenCalledWith(1, {
        name: 'Abonnement box',
        kind: 'box_app',
        frequency: 'monthly',
        price_cents: 3990,
        active: true,
      }),
    )
    expect(await screen.findByText(/39,90/)).toBeInTheDocument()
  })

  it('shows the Stripe error in the form and keeps the old price in the list', async () => {
    const user = userEvent.setup()
    vi.mocked(api.updateSubscriptionPlan).mockRejectedValue(
      new Error('Échec de la synchronisation Stripe : Invalid API Key provided'),
    )
    render(<SubscriptionPlansPage />)
    await waitFor(() =>
      expect(screen.getByText('Abonnement box')).toBeInTheDocument(),
    )

    await user.click(screen.getByRole('button', { name: /modifier abonnement box/i }))
    const price = screen.getByLabelText(/prix/i)
    await user.clear(price)
    await user.type(price, '39,90')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    expect(
      await screen.findByText(/synchronisation stripe : invalid api key/i),
    ).toBeInTheDocument()
    expect(screen.getByLabelText(/prix/i)).toBeInTheDocument()
    expect(screen.getByText(/34,90/)).toBeInTheDocument()
  })

  it('rejects an invalid price client-side', async () => {
    const user = userEvent.setup()
    render(<SubscriptionPlansPage />)
    await waitFor(() =>
      expect(screen.getByText('Abonnement box')).toBeInTheDocument(),
    )

    await user.click(screen.getByRole('button', { name: /modifier abonnement box/i }))
    const price = screen.getByLabelText(/prix/i)
    await user.clear(price)
    await user.type(price, 'abc')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    expect(await screen.findByText(/prix doit être/i)).toBeInTheDocument()
    expect(api.updateSubscriptionPlan).not.toHaveBeenCalled()
  })

  it('lists several plans with their kind', async () => {
    vi.mocked(api.getSubscriptionPlans).mockResolvedValue([
      existing,
      { ...existing, id: 2, name: 'Accès app', kind: 'app_only', price_cents: 1000 },
      { ...existing, id: 3, name: 'Box seule', kind: 'box', price_cents: 3000 },
    ])
    render(<SubscriptionPlansPage />)

    expect(await screen.findByText('Accès app')).toBeInTheDocument()
    expect(screen.getByText('Box seule')).toBeInTheDocument()
    expect(screen.getByText('App seule')).toBeInTheDocument()
    expect(screen.getByText('Box découverte')).toBeInTheDocument()
    expect(screen.getByText('Box découverte + app')).toBeInTheDocument()
    expect(screen.queryByLabelText(/thème/i)).not.toBeInTheDocument()
  })

  it('creates a plan with the selected kind', async () => {
    const user = userEvent.setup()
    vi.mocked(api.createSubscriptionPlan).mockResolvedValue({
      ...existing,
      id: 2,
      name: 'Accès app',
      kind: 'app_only',
      price_cents: 1000,
    })
    render(<SubscriptionPlansPage />)
    await screen.findByText('Abonnement box')

    await user.click(screen.getByRole('button', { name: /ajouter une formule/i }))
    await user.type(screen.getByLabelText('Nom'), 'Accès app')
    await user.selectOptions(screen.getByLabelText('Type'), 'app_only')
    await user.type(screen.getByLabelText(/prix/i), '10')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    await waitFor(() =>
      expect(api.createSubscriptionPlan).toHaveBeenCalledWith({
        name: 'Accès app',
        kind: 'app_only',
        frequency: 'monthly',
        price_cents: 1000,
        active: true,
      }),
    )
    expect(await screen.findByText('Accès app')).toBeInTheDocument()
  })

  it('keeps the kind when toggling a plan inactive', async () => {
    const user = userEvent.setup()
    vi.mocked(api.updateSubscriptionPlan).mockResolvedValue({
      ...existing,
      active: false,
    })
    render(<SubscriptionPlansPage />)
    await screen.findByText('Abonnement box')

    await user.click(screen.getByRole('button', { name: /désactiver/i }))

    await waitFor(() =>
      expect(api.updateSubscriptionPlan).toHaveBeenCalledWith(1, {
        name: 'Abonnement box',
        kind: 'box_app',
        frequency: 'monthly',
        price_cents: 3490,
        active: false,
      }),
    )
  })
})
