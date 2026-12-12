import { useEffect, useState, type FormEvent } from 'react'
import { Plus } from 'lucide-react'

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
  createPromoCode,
  disablePromoCode,
  getPromoCodes,
  type PromoCode,
  type PromoCodeInput,
} from '@/lib/api'
import { formatCents, formatDateTime, parsePriceCents } from '@/lib/format'

const selectClassName =
  'h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50'

function formatDiscount(code: PromoCode) {
  if (code.percent_off !== null) return `${code.percent_off} %`
  if (code.amount_off_cents !== null) return formatCents(code.amount_off_cents)
  return '-'
}

export function PromoCodesPage() {
  const [codes, setCodes] = useState<PromoCode[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [code, setCode] = useState('')
  const [kind, setKind] = useState('percent')
  const [value, setValue] = useState('')
  const [maxRedemptions, setMaxRedemptions] = useState('')
  const [expiresAt, setExpiresAt] = useState('')
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)

  useEffect(() => {
    getPromoCodes()
      .then(setCodes)
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
  }, [])

  function openSheet() {
    setCode('')
    setKind('percent')
    setValue('')
    setMaxRedemptions('')
    setExpiresAt('')
    setFormError(null)
    setSheetOpen(true)
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setFormError(null)

    const trimmed = code.trim()
    if (!/^[A-Za-z0-9-]{3,40}$/.test(trimmed)) {
      setFormError('Le code doit faire 3 à 40 caractères : lettres, chiffres, tirets')
      return
    }

    const input: PromoCodeInput = { code: trimmed }
    if (kind === 'percent') {
      const percent = Number(value.trim().replace(',', '.'))
      if (value.trim() === '' || !(percent > 0 && percent <= 100)) {
        setFormError('Le pourcentage doit être compris entre 0 et 100')
        return
      }
      if (Math.abs(percent * 100 - Math.round(percent * 100)) > 1e-9) {
        setFormError('Le pourcentage accepte au plus 2 décimales')
        return
      }
      input.percent_off = percent
    } else {
      const cents = parsePriceCents(value)
      if (cents === null || cents < 1) {
        setFormError('Le montant doit être valide')
        return
      }
      input.amount_off_cents = cents
    }

    if (maxRedemptions.trim() !== '') {
      const max = Number(maxRedemptions)
      if (!Number.isInteger(max) || max < 1) {
        setFormError("La limite d'utilisations doit être un entier positif")
        return
      }
      input.max_redemptions = max
    }

    if (expiresAt !== '') {
      const date = new Date(expiresAt)
      if (Number.isNaN(date.getTime()) || date.getTime() <= Date.now()) {
        setFormError("La date d'expiration doit être dans le futur")
        return
      }
      input.expires_at = date.toISOString()
    }

    setSaving(true)
    try {
      const saved = await createPromoCode(input)
      setCodes((prev) => [saved, ...(prev ?? [])])
      setSheetOpen(false)
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setSaving(false)
    }
  }

  async function onDisable(promo: PromoCode) {
    setError(null)
    try {
      const saved = await disablePromoCode(promo.id)
      setCodes((prev) => (prev ?? []).map((c) => (c.id === saved.id ? saved : c)))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erreur inconnue')
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">Codes promo</h1>
          <p className="text-muted-foreground">
            Codes de réduction saisis par les clients sur Stripe Checkout
          </p>
        </div>
        <Button onClick={openSheet}>
          <Plus />
          Créer un code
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
            <SheetTitle>Créer un code promo</SheetTitle>
            <SheetDescription>
              La réduction s'applique une seule fois (première facture pour un
              abonnement).
            </SheetDescription>
          </SheetHeader>
          <form
            onSubmit={onSubmit}
            noValidate
            className="flex flex-1 flex-col gap-4 px-4"
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="promo-code">Code</Label>
              <Input
                id="promo-code"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="promo-kind">Type de réduction</Label>
              <select
                id="promo-kind"
                className={selectClassName}
                value={kind}
                onChange={(e) => setKind(e.target.value)}
              >
                <option value="percent">Pourcentage</option>
                <option value="amount">Montant fixe</option>
              </select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="promo-value">
                {kind === 'percent' ? 'Réduction (%)' : 'Réduction (€)'}
              </Label>
              <Input
                id="promo-value"
                inputMode="decimal"
                value={value}
                onChange={(e) => setValue(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="promo-max">Utilisations maximum (optionnel)</Label>
              <Input
                id="promo-max"
                inputMode="numeric"
                value={maxRedemptions}
                onChange={(e) => setMaxRedemptions(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="promo-expires">Expire le (optionnel)</Label>
              <Input
                id="promo-expires"
                type="datetime-local"
                value={expiresAt}
                onChange={(e) => setExpiresAt(e.target.value)}
              />
            </div>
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
                {saving ? 'Création…' : 'Créer'}
              </Button>
            </div>
          </form>
        </SheetContent>
      </Sheet>

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Code</TableHead>
              <TableHead>Réduction</TableHead>
              <TableHead>Utilisations</TableHead>
              <TableHead>Expiration</TableHead>
              <TableHead>Statut</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {codes === null && !error
              ? Array.from({ length: 3 }, (_, i) => (
                  <TableRow key={i}>
                    <TableCell colSpan={6}>
                      <Skeleton className="h-10 w-full" />
                    </TableCell>
                  </TableRow>
                ))
              : codes?.map((promo) => (
                  <TableRow key={promo.id}>
                    <TableCell className="font-medium">{promo.code}</TableCell>
                    <TableCell>{formatDiscount(promo)}</TableCell>
                    <TableCell>
                      {promo.times_redeemed}
                      {promo.max_redemptions !== null &&
                        ` / ${promo.max_redemptions}`}
                    </TableCell>
                    <TableCell>
                      {promo.expires_at ? formatDateTime(promo.expires_at) : '-'}
                    </TableCell>
                    <TableCell>
                      <Badge variant={promo.active ? 'default' : 'secondary'}>
                        {promo.active ? 'Actif' : 'Désactivé'}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right">
                      {promo.active && (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => void onDisable(promo)}
                        >
                          Désactiver
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
            {codes !== null && codes.length === 0 && (
              <TableRow>
                <TableCell
                  colSpan={6}
                  className="h-24 text-center text-muted-foreground"
                >
                  Aucun code promo
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
