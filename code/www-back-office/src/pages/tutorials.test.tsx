import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'

import { TutorialsPage } from './tutorials'
import * as api from '@/lib/api'

vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  getBoxPlans: vi.fn(),
  getBoxTutorials: vi.fn(),
  getVideoAssets: vi.fn(),
  createTutorial: vi.fn(),
  updateTutorial: vi.fn(),
  deleteTutorial: vi.fn(),
  publishTutorial: vi.fn(),
  unpublishTutorial: vi.fn(),
  reorderBoxTutorials: vi.fn(),
}))

const plan: api.BoxPlan = {
  id: 7,
  theme: 'crochet',
  level: 1,
  name: 'Crochet debutant',
  slug: 'crochet-niveau-1',
  description: null,
  price_cents: 2490,
  active: true,
  created_at: '2026-11-01T00:00:00Z',
  updated_at: '2026-11-01T00:00:00Z',
}

function tutorial(overrides: Partial<api.Tutorial>): api.Tutorial {
  return {
    id: 1,
    boxPlanId: 7,
    position: 1,
    title: 'Premier tuto',
    slug: 'premier-tuto',
    description: null,
    durationSec: null,
    xp: 10,
    videoAssetId: 3,
    videoStatus: 'ready',
    status: 'draft',
    publishedAt: null,
    steps: [
      {
        id: 11,
        position: 1,
        title: 'Etape A',
        description: null,
        videoStartSec: null,
      },
    ],
    materials: [{ id: 21, position: 1, label: 'Crochet 4mm' }],
    ...overrides,
  }
}

const video: api.VideoAssetListItem = {
  id: 3,
  status: 'ready',
  filename: 'intro.mp4',
  sizeBytes: 100,
  createdAt: '2026-11-01T00:00:00Z',
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/tutorials?box=7']}>
      <TutorialsPage />
    </MemoryRouter>,
  )
}

async function ready() {
  await waitFor(() =>
    expect(screen.getByText('Premier tuto')).toBeInTheDocument(),
  )
}

beforeEach(() => {
  vi.mocked(api.getBoxPlans).mockReset().mockResolvedValue([plan])
  vi.mocked(api.getVideoAssets).mockReset().mockResolvedValue([video])
  vi.mocked(api.getBoxTutorials)
    .mockReset()
    .mockResolvedValue([
      tutorial({ id: 1, title: 'Premier tuto' }),
      tutorial({
        id: 2,
        title: 'Second tuto',
        position: 2,
        videoAssetId: null,
        videoStatus: null,
        steps: [],
      }),
    ])
  vi.mocked(api.createTutorial).mockReset()
  vi.mocked(api.updateTutorial).mockReset()
  vi.mocked(api.deleteTutorial).mockReset()
  vi.mocked(api.publishTutorial).mockReset()
  vi.mocked(api.unpublishTutorial).mockReset()
  vi.mocked(api.reorderBoxTutorials).mockReset()
})

describe('TutorialsPage', () => {
  it('lists the tutorials of the selected box with their status', async () => {
    renderPage()
    await ready()
    expect(api.getBoxTutorials).toHaveBeenCalledWith(7)
    expect(screen.getByText('Second tuto')).toBeInTheDocument()
    expect(screen.getAllByText('Brouillon')).toHaveLength(2)
  })

  it('creates a tutorial with ordered steps, materials and a video', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    vi.mocked(api.createTutorial).mockResolvedValue(
      tutorial({ id: 3, title: 'Nouveau', position: 3 }),
    )

    await user.click(screen.getByRole('button', { name: /ajouter un tuto/i }))
    await user.type(screen.getByLabelText(/^titre$/i), 'Nouveau')
    await user.clear(screen.getByLabelText(/points/i))
    await user.type(screen.getByLabelText(/points/i), '25')
    await user.selectOptions(screen.getByLabelText(/^vidéo$/i), '3')
    await user.click(screen.getByRole('button', { name: /ajouter une étape/i }))
    await user.type(screen.getByLabelText("Titre de l'étape 1"), 'Montage')
    await user.click(screen.getByRole('button', { name: /ajouter une étape/i }))
    await user.type(screen.getByLabelText("Titre de l'étape 2"), 'Finition')
    await user.click(screen.getByRole('button', { name: "Monter l'étape 2" }))
    await user.click(
      screen.getByRole('button', { name: /ajouter du matériel/i }),
    )
    await user.type(screen.getByLabelText('Matériel 1'), 'Laine')
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))

    await waitFor(() => expect(api.createTutorial).toHaveBeenCalled())
    expect(api.createTutorial).toHaveBeenCalledWith(7, {
      title: 'Nouveau',
      description: null,
      durationSec: null,
      xp: 25,
      videoAssetId: 3,
      steps: [
        { title: 'Finition', description: null, videoStartSec: null },
        { title: 'Montage', description: null, videoStartSec: null },
      ],
      materials: [{ label: 'Laine' }],
    })
    await waitFor(() => expect(screen.getByText('Nouveau')).toBeInTheDocument())
  })

  it('shows the preview of the tutorial being edited', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    await user.click(
      screen.getByRole('button', { name: 'Modifier Premier tuto' }),
    )
    const preview = screen.getByRole('region', { name: /aperçu/i })
    expect(within(preview).getByText('Premier tuto')).toBeInTheDocument()
    expect(
      within(preview).getByText(/10 points · intro\.mp4/),
    ).toBeInTheDocument()
    expect(within(preview).getByText('Etape A')).toBeInTheDocument()
    expect(within(preview).getByText('Crochet 4mm')).toBeInTheDocument()
  })

  it('refuses to save a blank step title without calling the API', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    await user.click(screen.getByRole('button', { name: /ajouter un tuto/i }))
    await user.type(screen.getByLabelText(/^titre$/i), 'X')
    await user.click(screen.getByRole('button', { name: /ajouter une étape/i }))
    await user.click(screen.getByRole('button', { name: /enregistrer/i }))
    expect(
      await screen.findByText("Le titre de l'étape 1 est obligatoire"),
    ).toBeInTheDocument()
    expect(api.createTutorial).not.toHaveBeenCalled()
  })

  it('publishes a tutorial and updates its badge', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    vi.mocked(api.publishTutorial).mockResolvedValue(
      tutorial({ id: 1, status: 'published' }),
    )
    const row = screen.getByText('Premier tuto').closest('tr')!
    await user.click(within(row).getByRole('button', { name: 'Publier' }))
    await waitFor(() =>
      expect(within(row).getByText('Publié')).toBeInTheDocument(),
    )
    expect(api.publishTutorial).toHaveBeenCalledWith(1)
    expect(
      within(row).getByRole('button', { name: 'Dépublier' }),
    ).toBeInTheDocument()
  })

  it('shows the API message when publishing is refused', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    vi.mocked(api.publishTutorial).mockRejectedValue(
      new Error('Impossible de publier : une vidéo prête est requise'),
    )
    const row = screen.getByText('Second tuto').closest('tr')!
    await user.click(within(row).getByRole('button', { name: 'Publier' }))
    expect(
      await screen.findByText(
        'Impossible de publier : une vidéo prête est requise',
      ),
    ).toBeInTheDocument()
    expect(within(row).getByText('Brouillon')).toBeInTheDocument()
  })

  it('reorders tutorials and sends the new id order', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    vi.mocked(api.reorderBoxTutorials).mockResolvedValue([
      tutorial({ id: 2, title: 'Second tuto', position: 1 }),
      tutorial({ id: 1, title: 'Premier tuto', position: 2 }),
    ])
    await user.click(screen.getByRole('button', { name: 'Monter Second tuto' }))
    await waitFor(() =>
      expect(api.reorderBoxTutorials).toHaveBeenCalledWith(7, [2, 1]),
    )
    const rows = screen.getAllByRole('row').slice(1)
    expect(within(rows[0]).getByText('Second tuto')).toBeInTheDocument()
  })

  it('restores the order when reordering fails', async () => {
    const user = userEvent.setup()
    renderPage()
    await ready()
    vi.mocked(api.reorderBoxTutorials).mockRejectedValue(new Error('Échec'))
    await user.click(screen.getByRole('button', { name: 'Monter Second tuto' }))
    expect(await screen.findByText('Échec')).toBeInTheDocument()
    const rows = screen.getAllByRole('row').slice(1)
    expect(within(rows[0]).getByText('Premier tuto')).toBeInTheDocument()
  })

  it('deletes a draft but offers no delete on a published tutorial', async () => {
    const user = userEvent.setup()
    vi.mocked(api.getBoxTutorials).mockResolvedValue([
      tutorial({
        id: 1,
        title: 'Premier tuto',
        status: 'published',
        publishedAt: '2026-11-02T00:00:00Z',
      }),
      tutorial({ id: 2, title: 'Second tuto', position: 2 }),
    ])
    vi.mocked(api.deleteTutorial).mockResolvedValue(null)
    renderPage()
    await ready()
    expect(
      screen.queryByRole('button', { name: 'Supprimer Premier tuto' }),
    ).not.toBeInTheDocument()
    await user.click(
      screen.getByRole('button', { name: 'Supprimer Second tuto' }),
    )
    await waitFor(() =>
      expect(screen.queryByText('Second tuto')).not.toBeInTheDocument(),
    )
    expect(api.deleteTutorial).toHaveBeenCalledWith(2)
  })
})
