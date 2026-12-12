import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { VideoUploader } from './video-uploader'
import { validateVideoFile } from '@/lib/video-validation'
import * as api from '@/lib/api'

vi.mock('@/lib/api', () => ({
  createVideoAsset: vi.fn(),
  completeVideoAsset: vi.fn(),
  failVideoAsset: vi.fn(),
  getVideoPreviewUrl: vi.fn(),
  getVideoPartUrl: vi.fn(),
  putToPresignedUrl: vi.fn(),
}))

const uploading: api.VideoAsset = {
  id: 7,
  status: 'uploading',
  sizeBytes: null,
  createdAt: '2026-12-01T00:00:00Z',
}
const ready: api.VideoAsset = { ...uploading, status: 'ready', sizeBytes: 11 }

function mp4(name = 'tuto.mp4') {
  return new File(['hello world'], name, { type: 'video/mp4' })
}

beforeEach(() => {
  vi.mocked(api.createVideoAsset).mockReset().mockResolvedValue({
    asset: uploading,
    upload: { mode: 'single', url: 'https://s3/put', expiresAt: '2026-12-01T00:15:00Z' },
  })
  vi.mocked(api.completeVideoAsset).mockReset().mockResolvedValue(ready)
  vi.mocked(api.failVideoAsset).mockReset().mockResolvedValue({ ...uploading, status: 'failed' })
  vi.mocked(api.getVideoPreviewUrl)
    .mockReset()
    .mockResolvedValue({ url: 'https://cdn/video.mp4?Signature=x', expiresAt: '' })
  vi.mocked(api.putToPresignedUrl).mockReset().mockResolvedValue({ etag: null })
})

describe('validateVideoFile', () => {
  it('rejects non-video, mismatched extension, empty and oversized files', () => {
    expect(validateVideoFile(new File(['x'], 'a.pdf', { type: 'application/pdf' }))).toMatch(/MP4 ou MOV/)
    expect(validateVideoFile(new File(['x'], 'a.pdf', { type: 'video/mp4' }))).toMatch(/extension/)
    expect(validateVideoFile(new File([], 'a.mp4', { type: 'video/mp4' }))).toMatch(/vide/)
    const big = new File(['x'], 'a.mp4', { type: 'video/mp4' })
    Object.defineProperty(big, 'size', { value: 3 * 1024 ** 3 })
    expect(validateVideoFile(big)).toMatch(/2 Go/)
    expect(validateVideoFile(mp4())).toBeNull()
  })
})

describe('VideoUploader', () => {
  it('uploads, finalizes, calls onReady and shows the signed preview', async () => {
    const onReady = vi.fn()
    const user = userEvent.setup()
    render(<VideoUploader onReady={onReady} />)

    await user.upload(screen.getByLabelText(/fichier vidéo/i), mp4())

    await waitFor(() => expect(screen.getByText(/vidéo prête/i)).toBeInTheDocument())
    expect(api.createVideoAsset).toHaveBeenCalledWith({
      filename: 'tuto.mp4',
      contentType: 'video/mp4',
      sizeBytes: 11,
    })
    expect(api.putToPresignedUrl).toHaveBeenCalledWith(
      'https://s3/put',
      expect.any(File),
      expect.any(Function),
    )
    expect(api.completeVideoAsset).toHaveBeenCalledWith(7, undefined)
    expect(onReady).toHaveBeenCalledWith(ready)
    await waitFor(() =>
      expect(screen.getByTestId('video-preview')).toHaveAttribute(
        'src',
        'https://cdn/video.mp4?Signature=x',
      ),
    )
  })

  it('rejects a non-video file without calling the API', async () => {
    const user = userEvent.setup({ applyAccept: false })
    render(<VideoUploader />)

    await user.upload(
      screen.getByLabelText(/fichier vidéo/i),
      new File(['x'], 'notes.pdf', { type: 'application/pdf' }),
    )

    expect(await screen.findByText(/MP4 ou MOV uniquement/)).toBeInTheDocument()
    expect(api.createVideoAsset).not.toHaveBeenCalled()
  })

  it('marks the asset failed on a network cut and retries with a fresh asset', async () => {
    const user = userEvent.setup()
    vi.mocked(api.putToPresignedUrl).mockRejectedValueOnce(new Error('Connexion perdue'))
    vi.mocked(api.createVideoAsset)
      .mockResolvedValueOnce({
        asset: uploading,
        upload: { mode: 'single', url: 'https://s3/put', expiresAt: '' },
      })
      .mockResolvedValueOnce({
        asset: { ...uploading, id: 8 },
        upload: { mode: 'single', url: 'https://s3/put2', expiresAt: '' },
      })
    vi.mocked(api.completeVideoAsset).mockResolvedValue({ ...ready, id: 8 })
    render(<VideoUploader />)

    await user.upload(screen.getByLabelText(/fichier vidéo/i), mp4())
    expect(await screen.findByText('Connexion perdue')).toBeInTheDocument()
    expect(api.failVideoAsset).toHaveBeenCalledWith(7, undefined)
    expect(api.completeVideoAsset).not.toHaveBeenCalled()

    await user.click(screen.getByRole('button', { name: /réessayer/i }))

    await waitFor(() => expect(screen.getByText(/vidéo prête \(n° 8\)/i)).toBeInTheDocument())
    expect(api.createVideoAsset).toHaveBeenCalledTimes(2)
    expect(api.completeVideoAsset).toHaveBeenCalledWith(8, undefined)
  })

  it('retries only the finalize step on the same asset when the response was lost', async () => {
    const user = userEvent.setup()
    vi.mocked(api.completeVideoAsset)
      .mockRejectedValueOnce(new Error('Réseau coupé'))
      .mockResolvedValueOnce(ready)
    render(<VideoUploader />)

    await user.upload(screen.getByLabelText(/fichier vidéo/i), mp4())
    expect(await screen.findByText('Réseau coupé')).toBeInTheDocument()
    expect(api.failVideoAsset).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: /réessayer/i }))

    await waitFor(() => expect(screen.getByText(/vidéo prête/i)).toBeInTheDocument())
    expect(api.createVideoAsset).toHaveBeenCalledTimes(1)
    expect(api.completeVideoAsset).toHaveBeenCalledTimes(2)
  })

  it('uploads multipart files part by part and completes with the collected ETags', async () => {
    const user = userEvent.setup()
    vi.mocked(api.createVideoAsset).mockResolvedValue({
      asset: uploading,
      upload: {
        mode: 'multipart',
        uploadId: 'up-1',
        partSize: 6,
        partCount: 2,
        expiresAt: '',
      },
    })
    vi.mocked(api.getVideoPartUrl)
      .mockResolvedValueOnce({ url: 'https://s3/p1', expiresAt: '' })
      .mockResolvedValueOnce({ url: 'https://s3/p2', expiresAt: '' })
    vi.mocked(api.putToPresignedUrl)
      .mockResolvedValueOnce({ etag: '"e1"' })
      .mockResolvedValueOnce({ etag: '"e2"' })
    render(<VideoUploader />)

    await user.upload(screen.getByLabelText(/fichier vidéo/i), mp4())

    await waitFor(() => expect(screen.getByText(/vidéo prête/i)).toBeInTheDocument())
    expect(api.getVideoPartUrl).toHaveBeenNthCalledWith(2, 7, 'up-1', 2)
    expect(api.completeVideoAsset).toHaveBeenCalledWith(7, {
      uploadId: 'up-1',
      parts: [
        { partNumber: 1, etag: '"e1"' },
        { partNumber: 2, etag: '"e2"' },
      ],
    })
  })

  it('shows a progress bar while uploading', async () => {
    const user = userEvent.setup()
    let resolveUpload: (v: { etag: string | null }) => void = () => undefined
    vi.mocked(api.putToPresignedUrl).mockImplementation(
      (_url, _body, onProgress) =>
        new Promise((resolve) => {
          onProgress(5)
          resolveUpload = resolve
        }),
    )
    render(<VideoUploader />)

    await user.upload(screen.getByLabelText(/fichier vidéo/i), mp4())

    const bar = await screen.findByRole('progressbar')
    expect(bar).toHaveAttribute('aria-valuenow', '45')
    resolveUpload({ etag: null })
    await waitFor(() => expect(screen.getByText(/vidéo prête/i)).toBeInTheDocument())
  })
})
