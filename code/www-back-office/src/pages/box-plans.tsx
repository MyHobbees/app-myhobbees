import { useEffect, useState, type FormEvent } from 'react'
import { Pencil, Plus } from 'lucide-react'
import { Link } from 'react-router'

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
  createBoxPlan,
  getBoxPlans,
  getBoxRatings,
  updateBoxPlan,
  type BoxPlan,
  type BoxPlanInput,
  type BoxRatingsSummary,
  type BoxTheme,
} from '@/lib/api'
import { formatCents, parsePriceCents } from '@/lib/format'

const selectClassName =
  'h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50'

const themeLabels: Record<BoxTheme, string> = {
  crochet: 'Crochet',
  tricot: 'Tricot',
  broderie: 'Broderie',
  macrame: 'Macramé',
  couture: 'Couture',
  peinture: 'Peinture',
}

function BoxRatingsSheet({
  plan,
  onClose,
}: {
  plan: BoxPlan | null
  onClose: () => void
}) {
  const [summary, setSummary] = useState<BoxRatingsSummary | null>(null)
  const [error, setError] = useState<string | null>(null)
  const planId = plan?.id

  useEffect(() => {
    if (planId === undefined) return
    let cancelled = false
    getBoxRatings(planId)
      .then((data) => {
        if (!cancelled) setSummary(data)
      })
      .catch((err) => {
        if (!cancelled)
          setError(err instanceof Error ? err.message : 'Erreur inconnue')
      })
    return () => {
      cancelled = true
      setSummary(null)
      setError(null)
    }
  }, [planId])

  return (
    <Sheet open={plan !== null} onOpenChange={(open) => !open && onClose()}>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>Avis : {plan?.name}</SheetTitle>
          <SheetDescription>
            Notes et commentaires laissés par les abonnés.
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-4 pb-4">
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          {!error && summary === null && <Skeleton className="h-20 w-full" />}
          {summary && (
            <>
              <p className="text-sm">
                <span className="text-2xl font-semibold">
                  {summary.average === null
                    ? '-'
                    : summary.average.toFixed(1)}
                </span>{' '}
                / 5 · {summary.count} avis
              </p>
              <ul className="text-sm text-muted-foreground">
                {(['5', '4', '3', '2', '1'] as const).map((stars) => (
                  <li key={stars}>
                    {stars} étoiles : {summary.distribution[stars]}
                  </li>
                ))}
              </ul>
              {summary.comments.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  Aucun commentaire
                </p>
              ) : (
                <ul className="flex flex-col gap-3">
                  {summary.comments.map((c, i) => (
                    <li key={i} className="rounded-md border p-3 text-sm">
                      <p className="font-medium">{c.stars} / 5</p>
                      <p className="whitespace-pre-wrap">{c.comment}</p>
                      <p className="text-xs text-muted-foreground">
                        {new Date(c.updated_at).toLocaleDateString('fr-FR')}
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}

function sortPlans(plans: BoxPlan[]) {
  return [...plans].sort(
    (a, b) =>
      boxThemes.indexOf(a.theme) - boxThemes.indexOf(b.theme) ||
      a.level - b.level,
  )
}

export function BoxPlansPage() {
  const [plans, setPlans] = useState<BoxPlan[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [ratingsPlan, setRatingsPlan] = useState<BoxPlan | null>(null)
  const [editing, setEditing] = useState<BoxPlan | null>(null)
  const [theme, setTheme] = useState('')
  const [level, setLevel] = useState('')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [price, setPrice] = useState('')
  const [active, setActive] = useState(true)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)

  useEffect(() => {
    getBoxPlans()
      .then((data) => setPlans(sortPlans(data)))
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
  }, [])

  function openSheet(plan: BoxPlan | null) {
    setEditing(plan)
    setTheme(plan?.theme ?? '')
    setLevel(plan ? String(plan.level) : '')
    setName(plan?.name ?? '')
    setDescription(plan?.description ?? '')
    setPrice(plan ? String(plan.price_cents / 100) : '')
    setActive(plan?.active ?? true)
    setFormError(null)
    setSheetOpen(true)
  }

  function upsert(saved: BoxPlan) {
    setPlans((prev) =>
      sortPlans([...(prev ?? []).filter((p) => p.id !== saved.id), saved]),
    )
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setFormError(null)

    const priceCents = parsePriceCents(price)
    if (!boxThemes.includes(theme as BoxTheme)) {
      setFormError('Le thème est obligatoire')
      return
    }
    if (!['1', '2', '3'].includes(level)) {
      setFormError('Le niveau doit être 1, 2 ou 3')
      return
    }
    if (name.trim() === '') {
      setFormError('Le nom est obligatoire')
      return
    }
    if (priceCents === null) {
      setFormError('Le prix doit être un montant valide')
      return
    }

    const input: BoxPlanInput = {
      theme: theme as BoxTheme,
      level: Number(level),
      name: name.trim(),
      description: description.trim() === '' ? null : description.trim(),
      price_cents: priceCents,
      active,
    }

    setSaving(true)
    try {
      const saved = editing
        ? await updateBoxPlan(editing.id, input)
        : await createBoxPlan(input)
      upsert(saved)
      setSheetOpen(false)
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setSaving(false)
    }
  }

  async function onToggleActive(plan: BoxPlan) {
    setError(null)
    try {
      const saved = await updateBoxPlan(plan.id, {
        theme: plan.theme,
        level: plan.level,
        name: plan.name,
        description: plan.description,
        price_cents: plan.price_cents,
        active: !plan.active,
      })
      upsert(saved)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erreur inconnue')
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">Box à l'unité</h1>
          <p className="text-muted-foreground">
            Formules vendues à l'unité, par thème et par niveau
          </p>
        </div>
        <Button onClick={() => openSheet(null)}>
          <Plus />
          Ajouter une box
        </Button>
      </div>

      {error && (
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Une erreur est survenue</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>
              {editing ? 'Modifier la box' : 'Ajouter une box'}
            </SheetTitle>
            <SheetDescription>
              Une seule box par couple thème et niveau.
            </SheetDescription>
          </SheetHeader>
          <form
            onSubmit={onSubmit}
            noValidate
            className="flex flex-1 flex-col gap-4 px-4"
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="box-theme">Thème</Label>
              <select
                id="box-theme"
                className={selectClassName}
                value={theme}
                onChange={(e) => setTheme(e.target.value)}
              >
                <option value="">Choisir un thème</option>
                {boxThemes.map((t) => (
                  <option key={t} value={t}>
                    {themeLabels[t]}
                  </option>
                ))}
              </select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="box-level">Niveau</Label>
              <select
                id="box-level"
                className={selectClassName}
                value={level}
                onChange={(e) => setLevel(e.target.value)}
              >
                <option value="">Choisir un niveau</option>
                {[1, 2, 3].map((l) => (
                  <option key={l} value={l}>
                    {l}
                  </option>
                ))}
              </select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="box-name">Nom</Label>
              <Input
                id="box-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="box-description">Description</Label>
              <Input
                id="box-description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="box-price">Prix (€)</Label>
              <Input
                id="box-price"
                inputMode="decimal"
                value={price}
                onChange={(e) => setPrice(e.target.value)}
              />
            </div>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={active}
                onChange={(e) => setActive(e.target.checked)}
                className="size-4 rounded border-input"
              />
              Active
            </label>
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

      <BoxRatingsSheet plan={ratingsPlan} onClose={() => setRatingsPlan(null)} />

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Thème</TableHead>
              <TableHead>Niveau</TableHead>
              <TableHead>Nom</TableHead>
              <TableHead>Prix</TableHead>
              <TableHead>Statut</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {plans === null && !error
              ? Array.from({ length: 3 }, (_, i) => (
                  <TableRow key={i}>
                    <TableCell colSpan={6}>
                      <Skeleton className="h-10 w-full" />
                    </TableCell>
                  </TableRow>
                ))
              : plans?.map((plan) => (
                  <TableRow key={plan.id}>
                    <TableCell>{themeLabels[plan.theme]}</TableCell>
                    <TableCell>{plan.level}</TableCell>
                    <TableCell className="font-medium">{plan.name}</TableCell>
                    <TableCell>{formatCents(plan.price_cents)}</TableCell>
                    <TableCell>
                      <Badge variant={plan.active ? 'default' : 'secondary'}>
                        {plan.active ? 'Active' : 'Inactive'}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Modifier ${plan.name}`}
                        onClick={() => openSheet(plan)}
                      >
                        <Pencil />
                      </Button>
                      <Button variant="ghost" size="sm" asChild>
                        <Link to={`/tutorials?box=${plan.id}`}>Tutos</Link>
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setRatingsPlan(plan)}
                      >
                        Avis
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => void onToggleActive(plan)}
                      >
                        {plan.active ? 'Désactiver' : 'Activer'}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
            {plans !== null && plans.length === 0 && (
              <TableRow>
                <TableCell
                  colSpan={6}
                  className="h-24 text-center text-muted-foreground"
                >
                  Aucune box
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
