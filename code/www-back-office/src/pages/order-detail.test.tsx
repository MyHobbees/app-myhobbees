import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'

import { OrderDetailPage } from './order-detail'
import * as api from '@/lib/api'

vi.mock('@/lib/api', () => ({
  getOrder: vi.fn(),
  createOrderLabel: vi.fn(),
  markOrderShipped: vi.fn(),
}))

const base: api.OrderDetail = {
  id: '5',
  name: '#5',
  processedAt: '2026-12-01T10:00:00Z',
  tags: [],
  financialStatus: 'PAID',
  fulfillmentStatus: 'UNFULFILLED',
  customer: { name: 'Alice', email: 'alice@test.fr' },
  itemsCount: 1,
  total: { amount: '45.90', currency: 'EUR' },
  orderType: 'one_off',
  paymentGateways: ['stripe'],
  subtotal: { amount: '45.90', currency: 'EUR' },
  shippingTotal: { amount: '0.00', currency: 'EUR' },
  taxTotal: { amount: '0.00', currency: 'EUR' },
  lineItems: [
    { title: 'Box Crochet', quantity: 1, unitPrice: { amount: '45.90', currency: 'EUR' } },
  ],
  fulfillments: [],
  labelStatus: 'none',
}

const created: api.OrderDetail = {
  ...base,
  labelStatus: 'created',
  tags: ['en-preparation'],
  labelUrl: 'https://label/5',
  trackingCode: 'TRK5',
  trackingUrl: 'https://track/5',
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/orders/5']}>
      <Routes>
        <Route path="/orders/:id" element={<OrderDetailPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('OrderDetailPage label panel', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('shows "non créée" with a plain create button when nothing failed', async () => {
    vi.mocked(api.getOrder).mockResolvedValue(base)
    renderPage()
    expect(await screen.findByText('Étiquette non créée')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: "Créer l'étiquette" })).toBeInTheDocument()
    expect(screen.queryByText('Achat automatique impossible')).not.toBeInTheDocument()
  })

  it('shows the reason and retries through the label route', async () => {
    const user = userEvent.setup()
    vi.mocked(api.getOrder)
      .mockResolvedValueOnce({ ...base, labelError: 'Téléphone du destinataire manquant' })
      .mockResolvedValueOnce(created)
    vi.mocked(api.createOrderLabel).mockResolvedValue({
      ok: true,
      labelUrl: 'https://label/5',
      trackingCode: 'TRK5',
      trackingUrl: 'https://track/5',
    })
    renderPage()
    expect(await screen.findByText('Téléphone du destinataire manquant')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /Réessayer l'achat/ }))

    await waitFor(() => expect(api.createOrderLabel).toHaveBeenCalledWith('5'))
    expect(await screen.findByText('Étiquette créée')).toBeInTheDocument()
    expect(screen.queryByText('Téléphone du destinataire manquant')).not.toBeInTheDocument()
  })

  it('shows the pending state with a recheck button', async () => {
    vi.mocked(api.getOrder).mockResolvedValue({ ...base, labelStatus: 'pending' })
    renderPage()
    expect(await screen.findByText('Étiquette en cours')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Relancer la vérification/ })).toBeInTheDocument()
  })

  it('offers the label download and tracking link once created', async () => {
    vi.mocked(api.getOrder).mockResolvedValue(created)
    renderPage()
    const download = await screen.findByRole('link', { name: /Télécharger l'étiquette/ })
    expect(download).toHaveAttribute('href', 'https://label/5')
    expect(screen.getByRole('link', { name: /Suivre le colis/ })).toHaveAttribute('href', 'https://track/5')
    expect(screen.getByText('TRK5')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Réessayer/ })).not.toBeInTheDocument()
  })

  it('refreshes the order after a failed attempt so the recorded reason shows', async () => {
    const user = userEvent.setup()
    vi.mocked(api.getOrder)
      .mockResolvedValueOnce(base)
      .mockResolvedValueOnce({ ...base, labelError: "Boxtal a refusé ou n'a pas répondu, réessayez" })
    vi.mocked(api.createOrderLabel).mockRejectedValue(new Error('Could not create label'))
    renderPage()
    await user.click(await screen.findByRole('button', { name: "Créer l'étiquette" }))
    expect(await screen.findByText("Boxtal a refusé ou n'a pas répondu, réessayez")).toBeInTheDocument()
    expect(screen.getByText('Could not create label')).toBeInTheDocument()
  })
})
