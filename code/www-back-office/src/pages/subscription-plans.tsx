import { useEffect, useState, type FormEvent } from 'react'
import { Pencil, Plus } from 'lucide-react'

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
  createSubscriptionPlan,
  getSubscriptionPlans,
  updateSubscriptionPlan,
  type SubscriptionKind,
  type SubscriptionPlan,
  type SubscriptionPlanInput,
} from '@/lib/api'
import { formatCents, parsePriceCents } from '@/lib/format'

const selectClassName =
  'h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50'

const frequencyLabels = { monthly: 'Mensuelle' } as const

const kindLabels: Record<SubscriptionKind, string> = {
  box: 'Box découverte',
  box_app: 'Box découverte + app',
  app_only: 'App seule',
}

export function SubscriptionPlansPage() {
  const [plans, setPlans] = useState<SubscriptionPlan[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [editing, setEditing] = useState<SubscriptionPlan | null>(null)
  const [name, setName] = useState('')
  const [kind, setKind] = useState<SubscriptionKind>('box_app')
  const [price, setPrice] = useState('')
  const [active, setActive] = useState(true)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)

  useEffect(() => {
    getSubscriptionPlans()
      .then(setPlans)
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
  }, [])

  function openSheet(plan: SubscriptionPlan | null) {
    setEditing(plan)
    setName(plan?.name ?? '')
    setKind(plan?.kind ?? 'box_app')
    setPrice(plan ? String(plan.price_cents / 100) : '')
    setActive(plan?.active ?? true)
    setFormError(null)
    setSheetOpen(true)
  }

  function upsert(saved: SubscriptionPlan) {
    setPlans((prev) =>
      [...(prev ?? []).filter((p) => p.id !== saved.id), saved].sort(
        (a, b) => a.id - b.id,
      ),
    )
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setFormError(null)

    const priceCents = parsePriceCents(price)
    if (name.trim() === '') {
      setFormError('Le nom est obligatoire')
      return
    }
    if (priceCents === null) {
      setFormError('Le prix doit être un montant valide')
      return
    }

    const input: SubscriptionPlanInput = {
      name: name.trim(),
      kind,
      frequency: 'monthly',
      price_cents: priceCents,
      active,
    }

    setSaving(true)
    try {
      const saved = editing
        ? await updateSubscriptionPlan(editing.id, input)
        : await createSubscriptionPlan(input)
      upsert(saved)
      setSheetOpen(false)
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setSaving(false)
    }
  }

  async function onToggleActive(plan: SubscriptionPlan) {
    setError(null)
    try {
      const saved = await updateSubscriptionPlan(plan.id, {
        name: plan.name,
        kind: plan.kind,
        frequency: plan.frequency,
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
          <h1 className="text-2xl font-semibold">Abonnement</h1>
          <p className="text-muted-foreground">
            Offres d'abonnement. Modifier le prix n'affecte pas les abonnements
            actifs existants.
          </p>
        </div>
        <Button onClick={() => openSheet(null)}>
          <Plus />
          Ajouter une formule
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
              {editing ? "Modifier l'abonnement" : 'Ajouter un abonnement'}
            </SheetTitle>
            <SheetDescription>
              Le prix est facturé à chaque période.
            </SheetDescription>
          </SheetHeader>
          <form
            onSubmit={onSubmit}
            noValidate
            className="flex flex-1 flex-col gap-4 px-4"
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="sub-name">Nom</Label>
              <Input
                id="sub-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="sub-kind">Type</Label>
              <select
                id="sub-kind"
                className={selectClassName}
                value={kind}
                onChange={(e) => setKind(e.target.value as SubscriptionKind)}
              >
                {(Object.keys(kindLabels) as SubscriptionKind[]).map((k) => (
                  <option key={k} value={k}>
                    {kindLabels[k]}
                  </option>
                ))}
              </select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="sub-frequency">Fréquence</Label>
              <select
                id="sub-frequency"
                className={selectClassName}
                value="monthly"
                disabled
              >
                <option value="monthly">{frequencyLabels.monthly}</option>
              </select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="sub-price">Prix (€)</Label>
              <Input
                id="sub-price"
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

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Nom</TableHead>
              <TableHead>Type</TableHead>
              <TableHead>Fréquence</TableHead>
              <TableHead>Prix</TableHead>
              <TableHead>Statut</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {plans === null && !error
              ? Array.from({ length: 2 }, (_, i) => (
                  <TableRow key={i}>
                    <TableCell colSpan={6}>
                      <Skeleton className="h-10 w-full" />
                    </TableCell>
                  </TableRow>
                ))
              : plans?.map((plan) => (
                  <TableRow key={plan.id}>
                    <TableCell className="font-medium">{plan.name}</TableCell>
                    <TableCell>{kindLabels[plan.kind]}</TableCell>
                    <TableCell>{frequencyLabels[plan.frequency]}</TableCell>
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
                  Aucune formule d'abonnement
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
