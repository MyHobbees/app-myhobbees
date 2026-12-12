import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'

import { BoxPlansPage } from './box-plans'
import * as api from '@/lib/api'

vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  getBoxPlans: vi.fn(),
  getBoxRatings: vi.fn(),
  createBoxPlan: vi.fn(),
  updateBoxPlan: vi.fn(),
}))

const existing: api.BoxPlan = {
  id: 1,
  theme: 'tricot',
  level: 1,
  name: 'Tricot debutant',
  slug: 'tricot-niveau-1',
  description: null,
  price_cents: 2490,
  active: true,
  created_at: '2026-11-01T00:00:00Z',
  updated_at: '2026-11-01T00:00:00Z',
}

beforeEach(() => {
  vi.mocked(api.getBoxPlans).mockReset().mockResolvedValue([existing])
  vi.mocked(api.createBoxPlan).mockReset()
  vi.mocked(api.updateBoxPlan).mockReset()
})

async function openForm() {
  const user = userEvent.setup()
  render(
    <MemoryRouter>
      <BoxPlansPage />
    </MemoryRouter>,
  )
  await waitFor(() =>
    expect(screen.getByText('Tricot debutant')).toBeInTheDocument(),
  )
  await user.click(screen.getByRole('button', { name: /ajouter une box/i }))
  return user
}

describe('BoxPlansPage', () => {
  it('creates a box plan and shows it in the list immediately', async () => {
    const user = await openForm()
    const created: api.BoxPlan = {
      ...existing,
      id: 2,
      theme: 'crochet',
      level: 2,
      name: 'Crochet intermediaire',
      price_cents: 2990,
    }
    vi.mocked(api.createBoxPlan).mockResolvedValue(created)

    await user.selectOptions(screen.getByLabelText(/thème/i), 'crochet')
    await user.selectOptions(screen.getByLabelText(/niveau/i), '2')
    await user.type(screen.getByLabelText(/^nom$/i), 'Crochet intermediaire')
    await user.type(screen.getByLabelText(/prix/i), '29,90')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    await waitFor(() =>
      expect(screen.getByText('Crochet intermediaire')).toBeInTheDocument(),
    )
    expect(api.createBoxPlan).toHaveBeenCalledWith({
      theme: 'crochet',
      level: 2,
      name: 'Crochet intermediaire',
      description: null,
      price_cents: 2990,
      active: true,
    })
  })

  it('offers Couture and Peinture and creates a couture plan', async () => {
    const user = await openForm()
    const select = screen.getByLabelText(/thème/i)
    expect(
      within(select).getByRole('option', { name: 'Couture' }),
    ).toBeInTheDocument()
    expect(
      within(select).getByRole('option', { name: 'Peinture' }),
    ).toBeInTheDocument()

    const created: api.BoxPlan = {
      ...existing,
      id: 3,
      theme: 'couture',
      level: 1,
      name: 'Couture debutant',
      price_cents: 2490,
    }
    vi.mocked(api.createBoxPlan).mockResolvedValue(created)

    await user.selectOptions(select, 'couture')
    await user.selectOptions(screen.getByLabelText(/niveau/i), '1')
    await user.type(screen.getByLabelText(/^nom$/i), 'Couture debutant')
    await user.type(screen.getByLabelText(/prix/i), '24,90')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    await waitFor(() =>
      expect(api.createBoxPlan).toHaveBeenCalledWith({
        theme: 'couture',
        level: 1,
        name: 'Couture debutant',
        description: null,
        price_cents: 2490,
        active: true,
      }),
    )
    expect(await screen.findByText('Couture debutant')).toBeInTheDocument()
  })

  it('shows the Stripe error in the form and does not add the plan', async () => {
    const user = await openForm()
    vi.mocked(api.createBoxPlan).mockRejectedValue(
      new Error('Échec de la synchronisation Stripe : Invalid API Key provided'),
    )

    await user.selectOptions(screen.getByLabelText(/thème/i), 'crochet')
    await user.selectOptions(screen.getByLabelText(/niveau/i), '2')
    await user.type(screen.getByLabelText(/^nom$/i), 'Crochet intermediaire')
    await user.type(screen.getByLabelText(/prix/i), '29,90')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    expect(
      await screen.findByText(/synchronisation stripe : invalid api key/i),
    ).toBeInTheDocument()
    expect(screen.queryByText('Crochet intermediaire')).not.toBeInTheDocument()
  })

  it('rejects a missing theme client-side without calling the API', async () => {
    const user = await openForm()

    await user.selectOptions(screen.getByLabelText(/niveau/i), '1')
    await user.type(screen.getByLabelText(/^nom$/i), 'Sans theme')
    await user.type(screen.getByLabelText(/prix/i), '10')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    expect(await screen.findByText(/thème est obligatoire/i)).toBeInTheDocument()
    expect(api.createBoxPlan).not.toHaveBeenCalled()
  })

  it('offers only levels 1 to 3', async () => {
    await openForm()

    const options = Array.from(
      (screen.getByLabelText(/niveau/i) as HTMLSelectElement).options,
    ).map((o) => o.value)
    expect(options).toEqual(['', '1', '2', '3'])
  })

  it('deactivates a box plan from the list', async () => {
    const user = userEvent.setup()
    vi.mocked(api.updateBoxPlan).mockResolvedValue({ ...existing, active: false })
    render(
      <MemoryRouter>
        <BoxPlansPage />
      </MemoryRouter>,
    )
    await waitFor(() =>
      expect(screen.getByText('Tricot debutant')).toBeInTheDocument(),
    )

    await user.click(screen.getByRole('button', { name: /désactiver/i }))

    await waitFor(() => expect(screen.getByText('Inactive')).toBeInTheDocument())
    expect(api.updateBoxPlan).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ active: false }),
    )
  })

  it('shows the average, the count and the comments of a box', async () => {
    vi.mocked(api.getBoxRatings).mockResolvedValue({
      count: 2,
      average: 4.5,
      distribution: { '1': 0, '2': 0, '3': 0, '4': 1, '5': 1 },
      comments: [
        {
          stars: 4,
          comment: 'Très joli',
          created_at: '2026-11-02T00:00:00Z',
          updated_at: '2026-11-02T00:00:00Z',
        },
      ],
    })
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <BoxPlansPage />
      </MemoryRouter>,
    )
    await waitFor(() =>
      expect(screen.getByText('Tricot debutant')).toBeInTheDocument(),
    )
    await user.click(screen.getByRole('button', { name: 'Avis' }))
    await waitFor(() => expect(screen.getByText('4.5')).toBeInTheDocument())
    expect(api.getBoxRatings).toHaveBeenCalledWith(1)
    expect(screen.getByText(/2 avis/)).toBeInTheDocument()
    expect(screen.getByText('Très joli')).toBeInTheDocument()
  })
})
