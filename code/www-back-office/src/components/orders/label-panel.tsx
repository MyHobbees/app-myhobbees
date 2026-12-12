import { Download, ExternalLink, RotateCw, Tag } from 'lucide-react'

import { StatusBadge } from '@/components/orders/order-status'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import type { OrderDetail } from '@/lib/api'

const statusBadge = {
  none: { label: 'Étiquette non créée', className: 'bg-muted text-muted-foreground' },
  pending: {
    label: 'Étiquette en cours',
    className: 'bg-amber-500/15 text-amber-600 dark:text-amber-400',
  },
  created: {
    label: 'Étiquette créée',
    className: 'bg-green-500/15 text-green-600 dark:text-green-400',
  },
} as const

export function LabelPanel({
  order,
  acting,
  onCreate,
}: {
  order: OrderDetail
  acting: boolean
  onCreate: () => void
}) {
  const status = order.labelStatus ?? 'none'
  const badge = statusBadge[status]
  const shipped = order.fulfillmentStatus === 'FULFILLED'
  const retry = !!order.labelError

  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-2">
        <CardTitle className="flex items-center gap-2">
          <Tag className="size-4" />
          Étiquette et suivi
        </CardTitle>
        <StatusBadge label={badge.label} className={badge.className} />
      </CardHeader>
      <CardContent className="flex flex-col gap-3 text-sm">
        {status === 'none' && order.labelError && (
          <Alert variant="destructive">
            <AlertTitle>Achat automatique impossible</AlertTitle>
            <AlertDescription>{order.labelError}</AlertDescription>
          </Alert>
        )}
        {status === 'pending' && (
          <p className="text-muted-foreground">
            Boxtal prépare l'étiquette, elle apparaîtra ici dès qu'elle est
            disponible. Vous pouvez relancer la vérification.
          </p>
        )}
        {status === 'created' && order.labelUrl && (
          <Button variant="outline" asChild>
            <a href={order.labelUrl} target="_blank" rel="noreferrer">
              <Download />
              Télécharger l'étiquette
            </a>
          </Button>
        )}
        {status === 'created' && (
          <div className="flex flex-col gap-2">
            {order.trackingCode ? (
              <div className="flex justify-between">
                <span className="text-muted-foreground">N° de suivi</span>
                <span className="font-medium">{order.trackingCode}</span>
              </div>
            ) : (
              <span className="text-muted-foreground">
                Pas encore de numéro de suivi
              </span>
            )}
            {order.trackingUrl && (
              <a
                href={order.trackingUrl}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-2 text-brand hover:underline"
              >
                <ExternalLink className="size-4" />
                Suivre le colis
              </a>
            )}
          </div>
        )}
        {!shipped && status !== 'created' && (
          <Button disabled={acting} onClick={onCreate}>
            {status === 'pending' ? (
              <>
                <RotateCw />
                Relancer la vérification
              </>
            ) : retry ? (
              <>
                <RotateCw />
                Réessayer l'achat
              </>
            ) : (
              "Créer l'étiquette"
            )}
          </Button>
        )}
        {!shipped && status === 'created' && !order.trackingCode && (
          <Button variant="outline" disabled={acting} onClick={onCreate}>
            <RotateCw />
            Récupérer le suivi
          </Button>
        )}
      </CardContent>
    </Card>
  )
}
