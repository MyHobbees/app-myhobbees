import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import { ArrowLeft } from 'lucide-react'

import { AppUserStatusBadge } from '@/pages/app-users'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  disableAppUser,
  enableAppUser,
  getAppUser,
  resendAppUserAccess,
  type AppUserDetail,
} from '@/lib/api'
import { formatDate, formatDateTime } from '@/lib/format'

const accessReasons = {
  subscription: 'Abonnement',
  one_off: 'Achat unique',
  none: 'Aucun',
} as const

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between gap-4 text-sm">
      <span className="text-muted-foreground">{label}</span>
      <span className="text-right font-medium">{value}</span>
    </div>
  )
}

export function AppUserDetailPage() {
  const { id } = useParams()
  const [user, setUser] = useState<AppUserDetail | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [confirmDisable, setConfirmDisable] = useState(false)

  useEffect(() => {
    if (!id) return
    getAppUser(id)
      .then(setUser)
      .catch((err) =>
        setError(err instanceof Error ? err.message : 'Erreur inconnue'),
      )
  }, [id])

  async function run(action: () => Promise<unknown>, success: string) {
    if (!id) return
    setBusy(true)
    setNotice(null)
    setActionError(null)
    try {
      await action()
      setUser(await getAppUser(id))
      setNotice(success)
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setBusy(false)
      setConfirmDisable(false)
    }
  }

  if (error) {
    return (
      <div className="flex flex-col items-start gap-4">
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Impossible de charger l'utilisateur</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
        <Button variant="outline" asChild>
          <Link to="/app-users">
            <ArrowLeft />
            Retour aux utilisateurs
          </Link>
        </Button>
      </div>
    )
  }

  if (!user) {
    return <Skeleton className="h-64 w-full" />
  }

  const access = user.catalogueAccess

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="outline" size="icon" asChild>
          <Link to="/app-users" aria-label="Retour aux utilisateurs">
            <ArrowLeft />
          </Link>
        </Button>
        <div className="flex flex-col">
          <h1 className="text-2xl font-semibold">{user.username}</h1>
          <span className="text-sm text-muted-foreground">{user.email}</span>
        </div>
        <AppUserStatusBadge status={user.status} />
        <div className="ml-auto flex gap-2">
          {user.status === 'pending_activation' && (
            <Button
              variant="outline"
              disabled={busy}
              onClick={() =>
                run(() => resendAppUserAccess(user.id), 'Email d\'activation renvoyé.')
              }
            >
              Renvoyer l'accès
            </Button>
          )}
          {user.status === 'disabled' ? (
            <Button
              disabled={busy}
              onClick={() => run(() => enableAppUser(user.id), 'Compte réactivé.')}
            >
              Réactiver
            </Button>
          ) : (
            <Button
              variant="destructive"
              disabled={busy}
              onClick={() => setConfirmDisable(true)}
            >
              Désactiver
            </Button>
          )}
        </div>
      </div>

      {notice && (
        <Alert className="max-w-xl">
          <AlertDescription>{notice}</AlertDescription>
        </Alert>
      )}
      {actionError && (
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Action impossible</AlertTitle>
          <AlertDescription>{actionError}</AlertDescription>
        </Alert>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Compte</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-2">
            <Row label="Nom affiché" value={user.displayName} />
            <Row label="Inscrit le" value={formatDate(user.createdAt)} />
            <Row
              label="Activé le"
              value={user.activatedAt ? formatDate(user.activatedAt) : '—'}
            />
            <Row
              label="Dernière connexion"
              value={user.lastLoginAt ? formatDateTime(user.lastLoginAt) : '—'}
            />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Accès au catalogue</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-2">
            <Row label="Accès" value={access.hasAccess ? 'Oui' : 'Non'} />
            <Row label="Origine" value={accessReasons[access.reason]} />
            <Row
              label="Fin d'accès"
              value={
                access.accessUntil
                  ? formatDate(access.accessUntil)
                  : access.hasAccess
                    ? 'Sans date de fin'
                    : '—'
              }
            />
            {user.subscriptions.map((s, i) => (
              <Row
                key={i}
                label={`Abonnement (${s.status})`}
                value={`jusqu'au ${formatDate(s.currentPeriodEnd)}`}
              />
            ))}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Progression</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-2">
            <Row label="Niveau" value={String(user.progress.levelInfo.level)} />
            <Row label="Points" value={String(user.progress.points)} />
            <Row
              label="Tutoriels terminés"
              value={`${user.progress.tutorialsCompleted} / ${user.progress.tutorialsStarted} commencés`}
            />
            <Row label="Badges" value={String(user.progress.badges)} />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Sanctions</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-2">
            <Row
              label="Suspendu jusqu'au"
              value={user.suspendedUntil ? formatDateTime(user.suspendedUntil) : '—'}
            />
            {user.sanctions.length === 0 ? (
              <p className="text-sm text-muted-foreground">Aucune sanction.</p>
            ) : (
              user.sanctions.map((s, i) => (
                <Row
                  key={i}
                  label={`${s.action} · ${formatDate(s.createdAt)}`}
                  value={s.reason ?? '—'}
                />
              ))
            )}
          </CardContent>
        </Card>
      </div>

      <AlertDialog open={confirmDisable} onOpenChange={setConfirmDisable}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Désactiver ce compte ?</AlertDialogTitle>
            <AlertDialogDescription>
              {user.email} ne pourra plus se connecter et sera déconnecté dans la minute.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Annuler</AlertDialogCancel>
            <AlertDialogAction
              disabled={busy}
              onClick={(e) => {
                e.preventDefault()
                run(() => disableAppUser(user.id), 'Compte désactivé.')
              }}
            >
              Désactiver
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
