import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { Search } from 'lucide-react'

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
import { getAppUsers, type AppUserStatus, type AppUserSummary } from '@/lib/api'
import { formatDate, formatDateTime } from '@/lib/format'

export const appUserStatusLabels: Record<AppUserStatus, string> = {
  pending_activation: 'En attente',
  active: 'Actif',
  disabled: 'Désactivé',
}

export function AppUserStatusBadge({ status }: { status: AppUserStatus }) {
  return (
    <Badge variant={status === 'active' ? 'default' : status === 'disabled' ? 'destructive' : 'outline'}>
      {appUserStatusLabels[status]}
    </Badge>
  )
}

export function AppUsersPage() {
  const navigate = useNavigate()
  const [users, setUsers] = useState<AppUserSummary[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [search, setSearch] = useState('')

  useEffect(() => {
    const timer = setTimeout(() => {
      getAppUsers(search.trim())
        .then((rows) => {
          setError(null)
          setUsers(rows)
        })
        .catch((err) =>
          setError(err instanceof Error ? err.message : 'Erreur inconnue'),
        )
    }, 250)
    return () => clearTimeout(timer)
  }, [search])

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold">Utilisateurs app</h1>
        <p className="text-muted-foreground">Comptes de l'application</p>
      </div>

      {error && (
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Impossible de charger les utilisateurs</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <div className="relative w-full max-w-sm">
        <Search className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Rechercher par email ou pseudo…"
          className="pl-9"
        />
      </div>

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Utilisateur</TableHead>
              <TableHead>Statut</TableHead>
              <TableHead>Dernière connexion</TableHead>
              <TableHead className="text-right">Inscrit le</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {users === null && !error ? (
              Array.from({ length: 5 }, (_, i) => (
                <TableRow key={i}>
                  <TableCell colSpan={4}>
                    <Skeleton className="h-10 w-full" />
                  </TableCell>
                </TableRow>
              ))
            ) : users && users.length === 0 ? (
              <TableRow>
                <TableCell colSpan={4} className="text-muted-foreground">
                  Aucun utilisateur trouvé.
                </TableCell>
              </TableRow>
            ) : (
              users?.map((user) => (
                <TableRow
                  key={user.id}
                  onClick={() => navigate(`/app-users/${user.id}`)}
                  className="cursor-pointer hover:bg-muted/50"
                >
                  <TableCell>
                    <div className="flex flex-col">
                      <span className="font-medium">{user.username}</span>
                      <span className="text-xs text-muted-foreground">{user.email}</span>
                    </div>
                  </TableCell>
                  <TableCell>
                    <AppUserStatusBadge status={user.status} />
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    {user.lastLoginAt ? formatDateTime(user.lastLoginAt) : '—'}
                  </TableCell>
                  <TableCell className="text-right text-muted-foreground">
                    {formatDate(user.createdAt)}
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
