import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'

import { AppUserDetailPage } from './app-user-detail'
import * as api from '@/lib/api'

vi.mock('@/lib/api', () => ({
  getAppUser: vi.fn(),
  resendAppUserAccess: vi.fn(),
  disableAppUser: vi.fn(),
  enableAppUser: vi.fn(),
}))

const base: api.AppUserDetail = {
  id: '7',
  email: 'lea@test.fr',
  username: 'lea',
  displayName: 'Léa',
  status: 'pending_activation',
  lastLoginAt: null,
  createdAt: '2026-11-01T00:00:00Z',
  activatedAt: null,
  catalogueAccess: { hasAccess: false, accessUntil: null, reason: 'none' },
  subscriptions: [],
  progress: {
    points: 0,
    levelInfo: { level: 1 },
    tutorialsStarted: 0,
    tutorialsCompleted: 0,
    badges: 0,
  },
  suspendedUntil: null,
  sanctions: [],
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/app-users/7']}>
      <Routes>
        <Route path="/app-users/:id" element={<AppUserDetailPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

beforeEach(() => {
  vi.mocked(api.getAppUser).mockReset().mockResolvedValue(base)
  vi.mocked(api.resendAppUserAccess).mockReset().mockResolvedValue({ sent: true })
  vi.mocked(api.disableAppUser).mockReset().mockResolvedValue({ id: '7', status: 'disabled' })
  vi.mocked(api.enableAppUser).mockReset()
})

describe('AppUserDetailPage', () => {
  it('resends the access email for a pending account', async () => {
    const user = userEvent.setup()
    renderPage()
    await user.click(await screen.findByRole('button', { name: /renvoyer l'accès/i }))
    await waitFor(() => expect(api.resendAppUserAccess).toHaveBeenCalledWith('7'))
    expect(await screen.findByText(/email d'activation renvoyé/i)).toBeInTheDocument()
  })

  it('asks for confirmation before disabling, then shows the disabled state', async () => {
    const user = userEvent.setup()
    renderPage()
    await user.click(await screen.findByRole('button', { name: /^désactiver$/i }))
    expect(api.disableAppUser).not.toHaveBeenCalled()

    vi.mocked(api.getAppUser).mockResolvedValue({ ...base, status: 'disabled' })
    const dialog = await screen.findByRole('alertdialog')
    await user.click(
      Array.from(dialog.querySelectorAll('button')).find((b) => b.textContent === 'Désactiver')!,
    )
    await waitFor(() => expect(api.disableAppUser).toHaveBeenCalledWith('7'))
    expect(await screen.findByRole('button', { name: /réactiver/i })).toBeInTheDocument()
  })

  it('shows an error when the action fails', async () => {
    const user = userEvent.setup()
    vi.mocked(api.resendAppUserAccess).mockRejectedValue(new Error('Email sending is disabled'))
    renderPage()
    await user.click(await screen.findByRole('button', { name: /renvoyer l'accès/i }))
    expect(await screen.findByText('Email sending is disabled')).toBeInTheDocument()
  })
})
