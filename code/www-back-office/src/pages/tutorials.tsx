import { useEffect, useState, type FormEvent } from 'react'
import { ArrowDown, ArrowUp, Pencil, Plus, Trash2 } from 'lucide-react'
import { useSearchParams } from 'react-router'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  boxThemes,
  createTutorial,
  deleteTutorial,
  getBoxPlans,
  getBoxTutorials,
  getVideoAssets,
  publishTutorial,
  reorderBoxTutorials,
  unpublishTutorial,
  updateTutorial,
  type BoxPlan,
  type Tutorial,
  type TutorialInput,
  type VideoAssetListItem,
} from '@/lib/api'

const selectClassName =
  'h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50'

type StepDraft = {
  key: number
  id?: number
  title: string
  description: string
  videoStartSec: string
}

type MaterialDraft = { key: number; label: string }

function sortPlans(plans: BoxPlan[]) {
  return [...plans].sort(
    (a, b) =>
      boxThemes.indexOf(a.theme) - boxThemes.indexOf(b.theme) ||
      a.level - b.level,
  )
}

function parseOptionalInt(value: string): number | null | undefined {
  const trimmed = value.trim()
  if (trimmed === '') return null
  if (!/^\d+$/.test(trimmed)) return undefined
  return Number(trimmed)
}

function move<T>(list: T[], index: number, delta: number) {
  const target = index + delta
  if (target < 0 || target >= list.length) return list
  const next = [...list]
  ;[next[index], next[target]] = [next[target], next[index]]
  return next
}

export function TutorialsPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const [plans, setPlans] = useState<BoxPlan[] | null>(null)
  const [tutorials, setTutorials] = useState<Tutorial[] | null>(null)
  const [videos, setVideos] = useState<VideoAssetListItem[]>([])
  const [error, setError] = useState<string | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [editing, setEditing] = useState<Tutorial | null>(null)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [xp, setXp] = useState('0')
  const [duration, setDuration] = useState('')
  const [videoId, setVideoId] = useState('')
  const [steps, setSteps] = useState<StepDraft[]>([])
  const [materials, setMaterials] = useState<MaterialDraft[]>([])
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [nextKey, setNextKey] = useState(1)
  const [reordering, setReordering] = useState(false)

  const boxParam = Number(searchParams.get('box'))
  const boxId = Number.isInteger(boxParam) && boxParam > 0 ? boxParam : null

  useEffect(() => {
    getBoxPlans()
      .then((data) => setPlans(sortPlans(data)))
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
    getVideoAssets('ready')
      .then(setVideos)
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
  }, [])

  useEffect(() => {
    if (boxId === null) {
      setTutorials(null)
      return
    }
    let cancelled = false
    setTutorials(null)
    getBoxTutorials(boxId)
      .then((data) => {
        if (!cancelled) setTutorials(data)
      })
      .catch((err) => {
        if (!cancelled)
          setError(err instanceof Error ? err.message : 'Erreur inconnue')
      })
    return () => {
      cancelled = true
    }
  }, [boxId])

  function fail(err: unknown) {
    setError(err instanceof Error ? err.message : 'Erreur inconnue')
  }

  function upsert(saved: Tutorial) {
    setTutorials((prev) => {
      const list = prev ?? []
      return list.some((t) => t.id === saved.id)
        ? list.map((t) => (t.id === saved.id ? saved : t))
        : [...list, saved]
    })
  }

  function openSheet(tutorial: Tutorial | null) {
    let key = nextKey
    setEditing(tutorial)
    setTitle(tutorial?.title ?? '')
    setDescription(tutorial?.description ?? '')
    setXp(String(tutorial?.xp ?? 0))
    setDuration(
      tutorial?.durationSec != null ? String(tutorial.durationSec) : '',
    )
    setVideoId(tutorial?.videoAssetId != null ? String(tutorial.videoAssetId) : '')
    setSteps(
      (tutorial?.steps ?? []).map((s) => ({
        key: key++,
        id: s.id,
        title: s.title,
        description: s.description ?? '',
        videoStartSec: s.videoStartSec != null ? String(s.videoStartSec) : '',
      })),
    )
    setMaterials(
      (tutorial?.materials ?? []).map((m) => ({ key: key++, label: m.label })),
    )
    setNextKey(key)
    setFormError(null)
    setSheetOpen(true)
  }

  function buildInput(): TutorialInput | string {
    if (title.trim() === '') return 'Le titre est obligatoire'
    const xpValue = parseOptionalInt(xp)
    if (xpValue === undefined || xpValue === null) {
      return 'Les points doivent être un entier positif'
    }
    const durationValue = parseOptionalInt(duration)
    if (durationValue === undefined) return 'La durée doit être un entier'
    const builtSteps: TutorialInput['steps'] = []
    for (const [i, s] of steps.entries()) {
      if (s.title.trim() === '') {
        return `Le titre de l'étape ${i + 1} est obligatoire`
      }
      const start = parseOptionalInt(s.videoStartSec)
      if (start === undefined) {
        return `Le début vidéo de l'étape ${i + 1} doit être un entier`
      }
      builtSteps.push({
        ...(s.id !== undefined ? { id: s.id } : {}),
        title: s.title.trim(),
        description: s.description.trim() === '' ? null : s.description.trim(),
        videoStartSec: start,
      })
    }
    if (materials.some((m) => m.label.trim() === '')) {
      return 'Chaque élément de matériel doit avoir un libellé'
    }
    return {
      title: title.trim(),
      description: description.trim() === '' ? null : description.trim(),
      durationSec: durationValue,
      xp: xpValue,
      videoAssetId: videoId === '' ? null : Number(videoId),
      steps: builtSteps,
      materials: materials.map((m) => ({ label: m.label.trim() })),
    }
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setFormError(null)
    const input = buildInput()
    if (typeof input === 'string') {
      setFormError(input)
      return
    }
    if (boxId === null) return
    setSaving(true)
    try {
      const saved = editing
        ? await updateTutorial(editing.id, input)
        : await createTutorial(boxId, input)
      upsert(saved)
      setEditing(saved)
      setSheetOpen(false)
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setSaving(false)
    }
  }

  async function onPublishToggle(tutorial: Tutorial) {
    setError(null)
    try {
      upsert(
        tutorial.status === 'published'
          ? await unpublishTutorial(tutorial.id)
          : await publishTutorial(tutorial.id),
      )
    } catch (err) {
      fail(err)
    }
  }

  async function onDelete(tutorial: Tutorial) {
    setError(null)
    try {
      await deleteTutorial(tutorial.id)
      setTutorials((prev) => (prev ?? []).filter((t) => t.id !== tutorial.id))
    } catch (err) {
      fail(err)
    }
  }

  async function onMove(index: number, delta: number) {
    if (boxId === null || tutorials === null || reordering) return
    const reordered = move(tutorials, index, delta)
    if (reordered === tutorials) return
    setError(null)
    const previous = tutorials
    setTutorials(reordered)
    setReordering(true)
    try {
      setTutorials(
        await reorderBoxTutorials(
          boxId,
          reordered.map((t) => t.id),
        ),
      )
    } catch (err) {
      setTutorials(previous)
      fail(err)
    } finally {
      setReordering(false)
    }
  }

  const videoName =
    videos.find((v) => String(v.id) === videoId)?.filename ??
    (videoId !== '' ? `Vidéo #${videoId}` : null)

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">Tutos</h1>
          <p className="text-muted-foreground">
            Tutos de chaque box : étapes, matériel et publication
          </p>
        </div>
        <Button onClick={() => openSheet(null)} disabled={boxId === null}>
          <Plus />
          Ajouter un tuto
        </Button>
      </div>

      {error && (
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Une erreur est survenue</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <div className="flex max-w-sm flex-col gap-2">
        <Label htmlFor="tutorials-box">Box</Label>
        <select
          id="tutorials-box"
          className={selectClassName}
          value={boxId ?? ''}
          onChange={(e) => {
            setError(null)
            setSearchParams(e.target.value ? { box: e.target.value } : {})
          }}
        >
          <option value="">Choisir une box</option>
          {plans?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name} (niveau {p.level})
            </option>
          ))}
        </select>
      </div>

      <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {editing ? 'Modifier le tuto' : 'Ajouter un tuto'}
            </SheetTitle>
            <SheetDescription>
              Un tuto se publie avec une vidéo prête et au moins une étape.
            </SheetDescription>
          </SheetHeader>
          <form
            onSubmit={onSubmit}
            noValidate
            className="flex flex-1 flex-col gap-4 px-4"
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="tutorial-title">Titre</Label>
              <Input
                id="tutorial-title"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="tutorial-description">Description</Label>
              <Input
                id="tutorial-description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="flex flex-col gap-2">
                <Label htmlFor="tutorial-xp">Points</Label>
                <Input
                  id="tutorial-xp"
                  inputMode="numeric"
                  value={xp}
                  onChange={(e) => setXp(e.target.value)}
                />
              </div>
              <div className="flex flex-col gap-2">
                <Label htmlFor="tutorial-duration">Durée (secondes)</Label>
                <Input
                  id="tutorial-duration"
                  inputMode="numeric"
                  value={duration}
                  onChange={(e) => setDuration(e.target.value)}
                />
              </div>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="tutorial-video">Vidéo</Label>
              <select
                id="tutorial-video"
                className={selectClassName}
                value={videoId}
                onChange={(e) => setVideoId(e.target.value)}
              >
                <option value="">Aucune vidéo</option>
                {videoId !== '' && !videos.some((v) => String(v.id) === videoId) && (
                  <option value={videoId}>Vidéo #{videoId}</option>
                )}
                {videos.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.filename} (#{v.id})
                  </option>
                ))}
              </select>
            </div>

            <div className="flex flex-col gap-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium">Étapes</h3>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setSteps((prev) => [
                      ...prev,
                      {
                        key: nextKey,
                        title: '',
                        description: '',
                        videoStartSec: '',
                      },
                    ])
                    setNextKey(nextKey + 1)
                  }}
                >
                  <Plus />
                  Ajouter une étape
                </Button>
              </div>
              {steps.map((s, i) => (
                <div
                  key={s.key}
                  className="flex flex-col gap-2 rounded-md border p-3"
                >
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-medium">{i + 1}.</span>
                    <Input
                      aria-label={`Titre de l'étape ${i + 1}`}
                      value={s.title}
                      onChange={(e) =>
                        setSteps((prev) =>
                          prev.map((x) =>
                            x.key === s.key
                              ? { ...x, title: e.target.value }
                              : x,
                          ),
                        )
                      }
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`Monter l'étape ${i + 1}`}
                      disabled={i === 0}
                      onClick={() => setSteps((prev) => move(prev, i, -1))}
                    >
                      <ArrowUp />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`Descendre l'étape ${i + 1}`}
                      disabled={i === steps.length - 1}
                      onClick={() => setSteps((prev) => move(prev, i, 1))}
                    >
                      <ArrowDown />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`Supprimer l'étape ${i + 1}`}
                      onClick={() =>
                        setSteps((prev) => prev.filter((x) => x.key !== s.key))
                      }
                    >
                      <Trash2 />
                    </Button>
                  </div>
                  <Input
                    aria-label={`Description de l'étape ${i + 1}`}
                    placeholder="Description"
                    value={s.description}
                    onChange={(e) =>
                      setSteps((prev) =>
                        prev.map((x) =>
                          x.key === s.key
                            ? { ...x, description: e.target.value }
                            : x,
                        ),
                      )
                    }
                  />
                  <Input
                    aria-label={`Début vidéo de l'étape ${i + 1} (secondes)`}
                    placeholder="Début dans la vidéo (secondes)"
                    inputMode="numeric"
                    value={s.videoStartSec}
                    onChange={(e) =>
                      setSteps((prev) =>
                        prev.map((x) =>
                          x.key === s.key
                            ? { ...x, videoStartSec: e.target.value }
                            : x,
                        ),
                      )
                    }
                  />
                </div>
              ))}
            </div>

            <div className="flex flex-col gap-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium">Matériel</h3>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setMaterials((prev) => [
                      ...prev,
                      { key: nextKey, label: '' },
                    ])
                    setNextKey(nextKey + 1)
                  }}
                >
                  <Plus />
                  Ajouter du matériel
                </Button>
              </div>
              {materials.map((m, i) => (
                <div key={m.key} className="flex items-center gap-2">
                  <Input
                    aria-label={`Matériel ${i + 1}`}
                    value={m.label}
                    onChange={(e) =>
                      setMaterials((prev) =>
                        prev.map((x) =>
                          x.key === m.key
                            ? { ...x, label: e.target.value }
                            : x,
                        ),
                      )
                    }
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={`Monter le matériel ${i + 1}`}
                    disabled={i === 0}
                    onClick={() => setMaterials((prev) => move(prev, i, -1))}
                  >
                    <ArrowUp />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={`Descendre le matériel ${i + 1}`}
                    disabled={i === materials.length - 1}
                    onClick={() => setMaterials((prev) => move(prev, i, 1))}
                  >
                    <ArrowDown />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={`Supprimer le matériel ${i + 1}`}
                    onClick={() =>
                      setMaterials((prev) => prev.filter((x) => x.key !== m.key))
                    }
                  >
                    <Trash2 />
                  </Button>
                </div>
              ))}
            </div>

            <section
              aria-label="Aperçu"
              className="flex flex-col gap-2 rounded-lg border bg-muted/40 p-4"
            >
              <h3 className="text-sm font-medium text-muted-foreground">
                Aperçu dans l'app
              </h3>
              <p className="text-lg font-semibold">
                {title.trim() || 'Titre du tuto'}
              </p>
              <p className="text-sm text-muted-foreground">
                {Number(xp) > 0 ? `${xp} points` : 'Aucun point'}
                {videoName ? ` · ${videoName}` : ' · Pas de vidéo'}
              </p>
              {description.trim() && (
                <p className="text-sm">{description.trim()}</p>
              )}
              {materials.some((m) => m.label.trim()) && (
                <div>
                  <p className="text-sm font-medium">Matériel</p>
                  <ul className="list-disc pl-5 text-sm">
                    {materials
                      .filter((m) => m.label.trim())
                      .map((m) => (
                        <li key={m.key}>{m.label.trim()}</li>
                      ))}
                  </ul>
                </div>
              )}
              {steps.length > 0 && (
                <ol className="list-decimal pl-5 text-sm">
                  {steps.map((s) => (
                    <li key={s.key}>{s.title.trim() || 'Étape sans titre'}</li>
                  ))}
                </ol>
              )}
            </section>

            {formError && (
              <Alert variant="destructive">
                <AlertDescription>{formError}</AlertDescription>
              </Alert>
            )}
            <div className="mt-auto flex justify-end gap-2 pb-4">
              <Button
                type="button"
                variant="outline"
                onClick={() => setSheetOpen(false)}
              >
                Annuler
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? 'Enregistrement…' : 'Enregistrer'}
              </Button>
            </div>
          </form>
        </SheetContent>
      </Sheet>

      {boxId !== null && (
        <div className="rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>#</TableHead>
                <TableHead>Titre</TableHead>
                <TableHead>Étapes</TableHead>
                <TableHead>Points</TableHead>
                <TableHead>Statut</TableHead>
                <TableHead className="text-right">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tutorials === null && !error
                ? Array.from({ length: 3 }, (_, i) => (
                    <TableRow key={i}>
                      <TableCell colSpan={6}>
                        <Skeleton className="h-10 w-full" />
                      </TableCell>
                    </TableRow>
                  ))
                : tutorials?.map((t, i) => (
                    <TableRow key={t.id}>
                      <TableCell>{i + 1}</TableCell>
                      <TableCell className="font-medium">{t.title}</TableCell>
                      <TableCell>{t.steps.length}</TableCell>
                      <TableCell>{t.xp}</TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            t.status === 'published' ? 'default' : 'secondary'
                          }
                        >
                          {t.status === 'published' ? 'Publié' : 'Brouillon'}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Monter ${t.title}`}
                          disabled={i === 0 || reordering}
                          onClick={() => void onMove(i, -1)}
                        >
                          <ArrowUp />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Descendre ${t.title}`}
                          disabled={
                            i === (tutorials?.length ?? 0) - 1 || reordering
                          }
                          onClick={() => void onMove(i, 1)}
                        >
                          <ArrowDown />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Modifier ${t.title}`}
                          onClick={() => openSheet(t)}
                        >
                          <Pencil />
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => void onPublishToggle(t)}
                        >
                          {t.status === 'published' ? 'Dépublier' : 'Publier'}
                        </Button>
                        {t.publishedAt === null && (
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={`Supprimer ${t.title}`}
                            onClick={() => void onDelete(t)}
                          >
                            <Trash2 />
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
              {tutorials !== null && tutorials.length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={6}
                    className="h-24 text-center text-muted-foreground"
                  >
                    Aucun tuto pour cette box
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  )
}
