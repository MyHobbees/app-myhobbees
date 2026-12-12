import { useEffect, useMemo, useState } from 'react'
import { Search } from 'lucide-react'

import { SubscriptionStatusBadge } from '@/components/orders/order-status'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { getSubscriptions, type Subscription } from '@/lib/api'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'

type ChipKey = 'all' | 'active' | 'failed' | 'canceled'

const chips: { key: ChipKey; label: string }[] = [
  { key: 'all', label: 'Tous' },
  { key: 'active', label: 'Actifs' },
  { key: 'failed', label: 'Paiement échoué' },
  { key: 'canceled', label: 'Annulés' },
]

const kindLabels: Record<Subscription['plan']['kind'], string> = {
  box: 'Box',
  box_app: 'Box + app',
  app_only: 'App seule',
}

const themeLabels: Record<string, string> = {
  crochet: 'Crochet',
  tricot: 'Tricot',
  broderie: 'Broderie',
  macrame: 'Macramé',
  couture: 'Couture',
  peinture: 'Peinture',
}

function matches(subscription: Subscription, chip: ChipKey) {
  switch (chip) {
    case 'active':
      return ['active', 'trialing'].includes(subscription.status)
    case 'failed':
      return ['past_due', 'unpaid'].includes(subscription.status)
    case 'canceled':
      return subscription.status === 'canceled'
    default:
      return true
  }
}

export function SubscriptionsPage() {
  const [subscriptions, setSubscriptions] = useState<Subscription[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [chip, setChip] = useState<ChipKey>('all')
  const [search, setSearch] = useState('')

  useEffect(() => {
    getSubscriptions()
      .then(setSubscriptions)
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
  }, [])

  const counts = useMemo(() => {
    const result = {} as Record<ChipKey, number>
    for (const { key } of chips) {
      result[key] = (subscriptions ?? []).filter((s) => matches(s, key)).length
    }
    return result
  }, [subscriptions])

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase()
    return (subscriptions ?? []).filter(
      (s) =>
        matches(s, chip) &&
        (!query ||
          s.customer.name.toLowerCase().includes(query) ||
          s.customer.email.toLowerCase().includes(query)),
    )
  }, [subscriptions, chip, search])

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold">Abonnés</h1>
        <p className="text-muted-foreground">
          Suivi des abonnements, de leur statut et de leur progression
        </p>
      </div>

      {error && (
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Impossible de charger les abonnés</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <div className="flex flex-wrap items-center gap-2">
        {chips.map((c) => (
          <button
            key={c.key}
            onClick={() => setChip(c.key)}
            className={cn(
              'rounded-full border px-3 py-1.5 text-sm transition-colors',
              chip === c.key
                ? 'border-transparent bg-primary text-primary-foreground'
                : 'text-muted-foreground hover:bg-muted',
            )}
          >
            {c.label}
            <span className={cn('ml-1.5', chip === c.key ? 'opacity-80' : 'opacity-60')}>
              {counts[c.key]}
            </span>
          </button>
        ))}
      </div>

      <div className="relative w-full max-w-sm">
        <Search className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Rechercher un abonné…"
          className="pl-9"
        />
      </div>

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Abonné</TableHead>
              <TableHead>Formule</TableHead>
              <TableHead>Mode</TableHead>
              <TableHead>Niveau</TableHead>
              <TableHead>Statut</TableHead>
              <TableHead>Fin de période</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {subscriptions === null && !error
              ? Array.from({ length: 5 }, (_, i) => (
                  <TableRow key={i}>
                    <TableCell colSpan={6}>
                      <Skeleton className="h-10 w-full" />
                    </TableCell>
                  </TableRow>
                ))
              : filtered.map((s) => (
                  <TableRow key={s.id}>
                    <TableCell>
                      <div className="flex flex-col">
                        <span className="font-medium">{s.customer.name}</span>
                        <span className="text-xs text-muted-foreground">
                          {s.customer.email}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className="flex flex-col">
                        <span>{s.plan.name}</span>
                        <span className="text-xs text-muted-foreground">
                          {kindLabels[s.plan.kind]}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell>
                      {s.mode === 'theme' && s.theme ? (
                        <Badge variant="outline">
                          {themeLabels[s.theme] ?? s.theme}
                        </Badge>
                      ) : (
                        <Badge variant="outline">Découverte</Badge>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground">
                      {s.currentLevel !== null ? `Niveau ${s.currentLevel}` : '—'}
                    </TableCell>
                    <TableCell>
                      <SubscriptionStatusBadge status={s.status} />
                    </TableCell>
                    <TableCell className="text-muted-foreground">
                      {formatDate(s.currentPeriodEnd)}
                    </TableCell>
                  </TableRow>
                ))}
            {subscriptions !== null && filtered.length === 0 && (
              <TableRow>
                <TableCell
                  colSpan={6}
                  className="h-24 text-center text-muted-foreground"
                >
                  Aucun abonné ne correspond aux filtres
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
