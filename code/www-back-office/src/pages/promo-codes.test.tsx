import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { PromoCodesPage } from './promo-codes'
import * as api from '@/lib/api'

vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  getPromoCodes: vi.fn(),
  createPromoCode: vi.fn(),
  disablePromoCode: vi.fn(),
}))

const existing: api.PromoCode = {
  id: 'promo_1',
  code: 'SUMMER10',
  active: true,
  percent_off: 10,
  amount_off_cents: null,
  max_redemptions: 5,
  times_redeemed: 2,
  expires_at: null,
  created_at: '2026-11-01T00:00:00Z',
}

beforeEach(() => {
  vi.mocked(api.getPromoCodes).mockReset().mockResolvedValue([existing])
  vi.mocked(api.createPromoCode).mockReset()
  vi.mocked(api.disablePromoCode).mockReset()
})

async function openForm() {
  const user = userEvent.setup()
  render(<PromoCodesPage />)
  await screen.findByText('SUMMER10')
  await user.click(screen.getByRole('button', { name: /créer un code/i }))
  return user
}

describe('PromoCodesPage', () => {
  it('lists codes with discount and usage', async () => {
    render(<PromoCodesPage />)
    expect(await screen.findByText('SUMMER10')).toBeInTheDocument()
    expect(screen.getByText(/10\s*%/)).toBeInTheDocument()
    expect(screen.getByText('2 / 5')).toBeInTheDocument()
  })

  it('creates a percent code and shows it in the list', async () => {
    const user = await openForm()
    vi.mocked(api.createPromoCode).mockResolvedValue({
      ...existing,
      id: 'promo_2',
      code: 'WELCOME20',
      percent_off: 20,
      max_redemptions: null,
    })

    await user.type(screen.getByLabelText(/^code$/i), 'WELCOME20')
    await user.type(screen.getByLabelText(/réduction \(%\)/i), '20')
    await user.click(screen.getByRole('button', { name: /^créer$/i }))

    await waitFor(() =>
      expect(api.createPromoCode).toHaveBeenCalledWith({
        code: 'WELCOME20',
        percent_off: 20,
      }),
    )
    expect(await screen.findByText('WELCOME20')).toBeInTheDocument()
  })

  it('creates a fixed amount code in cents', async () => {
    const user = await openForm()
    vi.mocked(api.createPromoCode).mockResolvedValue({
      ...existing,
      id: 'promo_3',
      code: 'FIVE',
      percent_off: null,
      amount_off_cents: 500,
    })

    await user.type(screen.getByLabelText(/^code$/i), 'FIVE')
    await user.selectOptions(screen.getByLabelText(/type de réduction/i), 'amount')
    await user.type(screen.getByLabelText(/réduction \(€\)/i), '5')
    await user.type(screen.getByLabelText(/utilisations maximum/i), '3')
    await user.click(screen.getByRole('button', { name: /^créer$/i }))

    await waitFor(() =>
      expect(api.createPromoCode).toHaveBeenCalledWith({
        code: 'FIVE',
        amount_off_cents: 500,
        max_redemptions: 3,
      }),
    )
  })

  it('rejects an invalid percentage without calling the API', async () => {
    const user = await openForm()
    await user.type(screen.getByLabelText(/^code$/i), 'BAD')
    await user.type(screen.getByLabelText(/réduction \(%\)/i), '150')
    await user.click(screen.getByRole('button', { name: /^créer$/i }))

    expect(await screen.findByText(/entre 0 et 100/i)).toBeInTheDocument()
    expect(api.createPromoCode).not.toHaveBeenCalled()
  })

  it('rejects a percentage with more than 2 decimals', async () => {
    const user = await openForm()
    await user.type(screen.getByLabelText(/^code$/i), 'BAD')
    await user.type(screen.getByLabelText(/réduction \(%\)/i), '12,345')
    await user.click(screen.getByRole('button', { name: /^créer$/i }))

    expect(await screen.findByText(/2 décimales/i)).toBeInTheDocument()
    expect(api.createPromoCode).not.toHaveBeenCalled()
  })

  it('disables a code', async () => {
    const user = userEvent.setup()
    vi.mocked(api.disablePromoCode).mockResolvedValue({
      ...existing,
      active: false,
    })
    render(<PromoCodesPage />)
    await screen.findByText('SUMMER10')

    await user.click(screen.getByRole('button', { name: /désactiver/i }))

    await waitFor(() =>
      expect(api.disablePromoCode).toHaveBeenCalledWith('promo_1'),
    )
    expect(await screen.findByText('Désactivé')).toBeInTheDocument()
  })
})
