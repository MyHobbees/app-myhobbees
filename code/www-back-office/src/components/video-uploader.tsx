import { useRef, useState, type ChangeEvent } from 'react'
import { CheckCircle2, Loader2, RotateCcw, Upload } from 'lucide-react'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  completeVideoAsset,
  createVideoAsset,
  failVideoAsset,
  getVideoPartUrl,
  getVideoPreviewUrl,
  putToPresignedUrl,
  type VideoAsset,
  type VideoPart,
} from '@/lib/api'
import { validateVideoFile } from '@/lib/video-validation'

function formatSize(bytes: number) {
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(1)} Go`
  return `${Math.max(1, Math.round(bytes / 1024 ** 2))} Mo`
}

// --- Component ---

type Phase = 'idle' | 'uploading' | 'finalizing' | 'ready' | 'error'

export function VideoUploader({
  onReady,
}: {
  onReady?: (asset: VideoAsset) => void
}) {
  const [phase, setPhase] = useState<Phase>('idle')
  const [file, setFile] = useState<File | null>(null)
  const [progress, setProgress] = useState(0)
  const [error, setError] = useState<string | null>(null)
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const [previewError, setPreviewError] = useState<string | null>(null)
  const [asset, setAsset] = useState<VideoAsset | null>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const pendingFinalize = useRef<{
    id: number
    multipart?: { uploadId: string; parts: VideoPart[] }
  } | null>(null)

  async function finalize(
    id: number,
    multipart?: { uploadId: string; parts: VideoPart[] },
  ) {
    setPhase('finalizing')
    setError(null)
    try {
      const ready = await completeVideoAsset(id, multipart)
      pendingFinalize.current = null
      setAsset(ready)
      setPhase('ready')
      onReady?.(ready)
      getVideoPreviewUrl(ready.id)
        .then((preview) => setPreviewUrl(preview.url))
        .catch((err) =>
          setPreviewError(err instanceof Error ? err.message : 'Aperçu indisponible'),
        )
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erreur inconnue')
      setPhase('error')
    }
  }

  async function upload(selected: File) {
    setPhase('uploading')
    setError(null)
    setProgress(0)
    let created: { asset: VideoAsset; uploadId?: string } | null = null
    let multipart: { uploadId: string; parts: VideoPart[] } | undefined
    let uploaded = false
    pendingFinalize.current = null
    try {
      const res = await createVideoAsset({
        filename: selected.name,
        contentType: selected.type,
        sizeBytes: selected.size,
      })
      created = {
        asset: res.asset,
        uploadId: res.upload.mode === 'multipart' ? res.upload.uploadId : undefined,
      }
      const onProgress = (loaded: number) =>
        setProgress(Math.min(100, Math.round((loaded / selected.size) * 100)))

      if (res.upload.mode === 'single') {
        await putToPresignedUrl(res.upload.url, selected, onProgress)
      } else {
        const parts: VideoPart[] = []
        const { partSize, partCount, uploadId } = res.upload
        for (let partNumber = 1; partNumber <= partCount; partNumber++) {
          const start = (partNumber - 1) * partSize
          const { url } = await getVideoPartUrl(res.asset.id, uploadId, partNumber)
          const { etag } = await putToPresignedUrl(
            url,
            selected.slice(start, start + partSize),
            (loaded) => onProgress(start + loaded),
          )
          if (!etag) throw new Error('ETag manquant dans la réponse du stockage')
          parts.push({ partNumber, etag })
        }
        multipart = { uploadId, parts }
      }

      uploaded = true
      pendingFinalize.current = { id: res.asset.id, multipart }
      setProgress(100)
      setPhase('finalizing')
      const ready = await completeVideoAsset(res.asset.id, multipart)
      pendingFinalize.current = null
      setAsset(ready)
      setPhase('ready')
      onReady?.(ready)
      getVideoPreviewUrl(ready.id)
        .then((preview) => setPreviewUrl(preview.url))
        .catch((err) =>
          setPreviewError(err instanceof Error ? err.message : 'Aperçu indisponible'),
        )
    } catch (err) {
      if (created && !uploaded) {
        failVideoAsset(created.asset.id, created.uploadId).catch(() => undefined)
      }
      setError(err instanceof Error ? err.message : 'Erreur inconnue')
      setPhase('error')
    }
  }

  function onFileChange(e: ChangeEvent<HTMLInputElement>) {
    const selected = e.target.files?.[0]
    if (!selected) return
    setPreviewUrl(null)
    setPreviewError(null)
    setAsset(null)
    const invalid = validateVideoFile(selected)
    if (invalid) {
      setFile(null)
      setError(invalid)
      setPhase('error')
      return
    }
    setFile(selected)
    void upload(selected)
  }

  function reset() {
    setPhase('idle')
    setFile(null)
    setError(null)
    setPreviewUrl(null)
    setPreviewError(null)
    setAsset(null)
    if (inputRef.current) inputRef.current.value = ''
  }

  const busy = phase === 'uploading' || phase === 'finalizing'

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-2">
        <Label htmlFor="video-file">Fichier vidéo (MP4 ou MOV, 2 Go max)</Label>
        <Input
          id="video-file"
          ref={inputRef}
          type="file"
          accept="video/mp4,video/quicktime,.mp4,.mov"
          disabled={busy}
          onChange={onFileChange}
        />
      </div>

      {busy && file && (
        <div className="grid gap-2">
          <div className="flex items-center justify-between text-sm">
            <span className="flex items-center gap-2">
              <Loader2 className="size-4 animate-spin" />
              {phase === 'finalizing' ? 'Finalisation…' : `Envoi de ${file.name}`}
            </span>
            <span className="text-muted-foreground">
              {progress} % · {formatSize(file.size)}
            </span>
          </div>
          <div
            role="progressbar"
            aria-label="Progression de l’envoi"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={progress}
            className="h-2 w-full overflow-hidden rounded-full bg-muted"
          >
            <div
              className="h-full bg-brand transition-[width]"
              style={{ width: `${progress}%` }}
            />
          </div>
        </div>
      )}

      {phase === 'error' && error && (
        <Alert variant="destructive">
          <AlertTitle>Envoi impossible</AlertTitle>
          <AlertDescription>
            <p>{error}</p>
            {file && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="mt-2"
                onClick={() => {
                  const pending = pendingFinalize.current
                  void (pending ? finalize(pending.id, pending.multipart) : upload(file))
                }}
              >
                <RotateCcw />
                Réessayer
              </Button>
            )}
          </AlertDescription>
        </Alert>
      )}

      {phase === 'ready' && asset && (
        <div className="grid gap-3">
          <p className="flex items-center gap-2 text-sm font-medium">
            <CheckCircle2 className="size-4 text-brand" />
            Vidéo prête (n° {asset.id})
            {asset.sizeBytes ? ` · ${formatSize(asset.sizeBytes)}` : ''}
          </p>
          {previewUrl && (
            <video
              data-testid="video-preview"
              src={previewUrl}
              controls
              className="max-h-96 w-full rounded-lg bg-black"
            />
          )}
          {previewError && (
            <Alert variant="destructive">
              <AlertDescription>{previewError}</AlertDescription>
            </Alert>
          )}
          <div>
            <Button type="button" variant="outline" size="sm" onClick={reset}>
              <Upload />
              Envoyer une autre vidéo
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}
