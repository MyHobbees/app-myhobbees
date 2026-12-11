import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { CheckoutSwitchPage } from './checkout-switch'
import * as api from '@/lib/api'
import { useEnvStore } from '@/stores/env'

vi.mock('@/lib/api', () => ({
  getCheckoutSetting: vi.fn(),
  setCheckoutEnabled: vi.fn(),
}))

beforeEach(() => {
  vi.mocked(api.getCheckoutSetting)
    .mockReset()
    .mockResolvedValue({ checkout_enabled: false })
  vi.mocked(api.setCheckoutEnabled).mockReset()
  useEnvStore.setState({ env: 'stg' })
})

describe('CheckoutSwitchPage', () => {
  it('shows the current state and environment', async () => {
    render(<CheckoutSwitchPage />)

    expect(await screen.findByText('Paiement désactivé')).toBeInTheDocument()
    expect(screen.getByTestId('env-badge')).toHaveTextContent('stg')
    expect(screen.getByRole('switch')).not.toBeChecked()
  })

  it('enables without confirmation on stg', async () => {
    const user = userEvent.setup()
    vi.mocked(api.setCheckoutEnabled).mockResolvedValue({
      checkout_enabled: true,
    })

    render(<CheckoutSwitchPage />)
    await screen.findByText('Paiement désactivé')
    await user.click(screen.getByRole('switch'))

    await waitFor(() => expect(api.setCheckoutEnabled).toHaveBeenCalledWith(true))
    expect(await screen.findByText('Paiement activé')).toBeInTheDocument()
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('requires confirmation before enabling on prd', async () => {
    const user = userEvent.setup()
    useEnvStore.setState({ env: 'prd' })
    vi.mocked(api.setCheckoutEnabled).mockResolvedValue({
      checkout_enabled: true,
    })

    render(<CheckoutSwitchPage />)
    await screen.findByText('Paiement désactivé')
    await user.click(screen.getByRole('switch'))

    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    expect(api.setCheckoutEnabled).not.toHaveBeenCalled()

    await user.click(
      screen.getByRole('button', { name: /activer en production/i }),
    )
    await waitFor(() => expect(api.setCheckoutEnabled).toHaveBeenCalledWith(true))
    expect(await screen.findByText('Paiement activé')).toBeInTheDocument()
  })

  it('requires confirmation when the environment is unknown', async () => {
    const user = userEvent.setup()
    useEnvStore.setState({ env: null })

    render(<CheckoutSwitchPage />)
    await screen.findByText('Paiement désactivé')
    await user.click(screen.getByRole('switch'))

    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    expect(api.setCheckoutEnabled).not.toHaveBeenCalled()
  })

  it('does not change anything when the prd confirmation is cancelled', async () => {
    const user = userEvent.setup()
    useEnvStore.setState({ env: 'prd' })

    render(<CheckoutSwitchPage />)
    await screen.findByText('Paiement désactivé')
    await user.click(screen.getByRole('switch'))
    await user.click(await screen.findByRole('button', { name: /annuler/i }))

    expect(api.setCheckoutEnabled).not.toHaveBeenCalled()
    expect(screen.getByText('Paiement désactivé')).toBeInTheDocument()
  })

  it('disables without confirmation on prd', async () => {
    const user = userEvent.setup()
    useEnvStore.setState({ env: 'prd' })
    vi.mocked(api.getCheckoutSetting).mockResolvedValue({
      checkout_enabled: true,
    })
    vi.mocked(api.setCheckoutEnabled).mockResolvedValue({
      checkout_enabled: false,
    })

    render(<CheckoutSwitchPage />)
    await screen.findByText('Paiement activé')
    await user.click(screen.getByRole('switch'))

    await waitFor(() => expect(api.setCheckoutEnabled).toHaveBeenCalledWith(false))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('shows an error and keeps the previous state when the update fails', async () => {
    const user = userEvent.setup()
    vi.mocked(api.setCheckoutEnabled).mockRejectedValue(new Error('Forbidden'))

    render(<CheckoutSwitchPage />)
    await screen.findByText('Paiement désactivé')
    await user.click(screen.getByRole('switch'))

    expect(await screen.findByText('Forbidden')).toBeInTheDocument()
    expect(screen.getByText('Paiement désactivé')).toBeInTheDocument()
  })

  it('shows a load error and keeps the switch disabled', async () => {
    vi.mocked(api.getCheckoutSetting).mockRejectedValue(new Error('boom'))

    render(<CheckoutSwitchPage />)

    expect(await screen.findByText('boom')).toBeInTheDocument()
    expect(screen.getByRole('switch')).toBeDisabled()
  })
})
