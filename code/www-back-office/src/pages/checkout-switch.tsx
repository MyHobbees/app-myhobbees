import { useEffect, useState } from 'react'
import { Loader2 } from 'lucide-react'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { getCheckoutSetting, setCheckoutEnabled } from '@/lib/api'
import { useEnvStore } from '@/stores/env'

export function CheckoutSwitchPage() {
  const env = useEnvStore((s) => s.env)
  const [enabled, setEnabled] = useState<boolean | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [confirmOpen, setConfirmOpen] = useState(false)

  useEffect(() => {
    let cancelled = false
    getCheckoutSetting()
      .then((setting) => {
        if (!cancelled) setEnabled(setting.checkout_enabled)
      })
      .catch((err) => {
        if (!cancelled) {
          setLoadError(err instanceof Error ? err.message : 'Erreur inconnue')
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  async function apply(next: boolean) {
    setSaving(true)
    setSaveError(null)
    try {
      const setting = await setCheckoutEnabled(next)
      setEnabled(setting.checkout_enabled)
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setSaving(false)
      setConfirmOpen(false)
    }
  }

  function onToggle(next: boolean) {
    if (next && env !== 'stg' && env !== 'loc') {
      setConfirmOpen(true)
      return
    }
    void apply(next)
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold">Paiement</h1>
        <p className="text-muted-foreground">
          Bascule la boutique entre le mode « Me prévenir » et le paiement réel
        </p>
      </div>

      <Card className="max-w-xl">
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            Paiement en ligne
            <Badge variant="secondary" data-testid="env-badge">
              {env ?? 'env inconnu'}
            </Badge>
          </CardTitle>
          <CardDescription>
            Désactivé : tous les boutons mènent à « Me prévenir ». Activé : le
            site propose les formules et redirige vers Stripe Checkout. Ce
            réglage ne concerne que l'environnement {env ?? 'courant'}.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {loadError && (
            <Alert variant="destructive">
              <AlertTitle>Impossible de charger le réglage</AlertTitle>
              <AlertDescription>{loadError}</AlertDescription>
            </Alert>
          )}

          <div className="flex items-center gap-3">
            <Switch
              id="checkout-enabled"
              checked={enabled === true}
              disabled={enabled === null || saving}
              onCheckedChange={onToggle}
            />
            <Label htmlFor="checkout-enabled">
              {enabled === null
                ? 'Chargement…'
                : enabled
                  ? 'Paiement activé'
                  : 'Paiement désactivé'}
            </Label>
            {saving && <Loader2 className="animate-spin" />}
          </div>

          {saveError && (
            <Alert variant="destructive">
              <AlertTitle>Échec de la mise à jour</AlertTitle>
              <AlertDescription>{saveError}</AlertDescription>
            </Alert>
          )}
        </CardContent>
      </Card>

      <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Activer le paiement en production ?</AlertDialogTitle>
            <AlertDialogDescription>
              Les visiteurs du site réel pourront acheter et payer avec de
              vraies cartes bancaires dès maintenant.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={saving}>Annuler</AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault()
                void apply(true)
              }}
              disabled={saving}
            >
              {saving ? 'Activation…' : 'Activer en production'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
