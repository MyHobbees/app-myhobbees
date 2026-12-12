import { useCallback, useEffect, useState } from 'react'

import { Alert, AlertDescription } from '@/components/ui/alert'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatDateTime } from '@/lib/format'
import {
  applyModerationAction,
  getModerationActions,
  getModerationFeed,
  getModerationReports,
  getModerationTopic,
  getModerationUser,
  type ModerationAction,
  type ModerationActionType,
  type ModerationContent,
  type ModerationReportGroup,
  type ModerationUserHistory,
} from '@/lib/moderation-api'
import { useModerationStore } from '@/stores/moderation'

const reasonLabels: Record<string, string> = {
  spam: 'Spam',
  inappropriate: 'Inapproprié',
  harassment: 'Harcèlement',
  other: 'Autre',
}

const statusLabels: Record<ModerationContent['status'], string> = {
  visible: 'Visible',
  hidden: 'Masqué',
  deleted: 'Supprimé',
}

const actionLabels: Record<ModerationActionType, string> = {
  hide: 'Masquage',
  delete: 'Suppression',
  restore: 'Rétablissement',
  dismiss_reports: 'Signalements ignorés',
  suspend: 'Suspension',
  unsuspend: 'Levée de suspension',
}

const targetLabels = { topic: 'Sujet', comment: 'Commentaire', user: 'Membre' }

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : 'Erreur inconnue'
}

function excerpt(content: ModerationContent) {
  const text = content.title ?? content.body
  return text.length > 80 ? `${text.slice(0, 80)}…` : text
}

function StatusBadge({ status }: { status: ModerationContent['status'] }) {
  return (
    <Badge variant={status === 'visible' ? 'secondary' : 'destructive'}>
      {statusLabels[status]}
    </Badge>
  )
}

function ContentTable({
  items,
  onSelect,
  extraHead,
  extraCell,
}: {
  items: ModerationContent[] | null
  onSelect: (content: ModerationContent) => void
  extraHead?: string
  extraCell?: (content: ModerationContent) => React.ReactNode
}) {
  const colSpan = extraHead ? 6 : 5
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Type</TableHead>
            <TableHead>Contenu</TableHead>
            <TableHead>Auteur</TableHead>
            {extraHead && <TableHead>{extraHead}</TableHead>}
            <TableHead>Statut</TableHead>
            <TableHead>Date</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items === null
            ? Array.from({ length: 3 }, (_, i) => (
                <TableRow key={i}>
                  <TableCell colSpan={colSpan}>
                    <Skeleton className="h-10 w-full" />
                  </TableCell>
                </TableRow>
              ))
            : items.map((item) => (
                <TableRow
                  key={`${item.targetType}-${item.targetId}`}
                  className="cursor-pointer"
                  onClick={() => onSelect(item)}
                >
                  <TableCell>{targetLabels[item.targetType]}</TableCell>
                  <TableCell className="max-w-md truncate font-medium">
                    {excerpt(item)}
                  </TableCell>
                  <TableCell>{item.author.displayName}</TableCell>
                  {extraCell && <TableCell>{extraCell(item)}</TableCell>}
                  <TableCell>
                    <StatusBadge status={item.status} />
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    {formatDateTime(item.createdAt)}
                  </TableCell>
                </TableRow>
              ))}
          {items !== null && items.length === 0 && (
            <TableRow>
              <TableCell
                colSpan={colSpan}
                className="h-24 text-center text-muted-foreground"
              >
                Aucun contenu
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  )
}

function ContentSheet({
  target,
  onClose,
  onChanged,
}: {
  target: ModerationContent | null
  onClose: () => void
  onChanged: () => void
}) {
  const [thread, setThread] = useState<{
    topic: ModerationContent
    comments: ModerationContent[]
  } | null>(null)
  const [history, setHistory] = useState<ModerationUserHistory | null>(null)
  const [selected, setSelected] = useState<ModerationContent | null>(null)
  const [reason, setReason] = useState('')
  const [days, setDays] = useState('7')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const [reloadKey, setReloadKey] = useState(0)

  const load = useCallback(async (content: ModerationContent) => {
    try {
      const t = await getModerationTopic(content.topicId)
      setThread(t)
      const all = [t.topic, ...t.comments]
      setSelected(
        all.find(
          (c) => c.targetType === content.targetType && c.targetId === content.targetId,
        ) ?? content,
      )
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [])

  useEffect(() => {
    setThread(null)
    setHistory(null)
    setSelected(target)
    setReason('')
    setError(null)
    if (target) void load(target)
  }, [target, load])

  const selectedAuthorId = selected?.author.id

  useEffect(() => {
    if (selectedAuthorId === undefined) return
    let cancelled = false
    setHistory(null)
    getModerationUser(selectedAuthorId)
      .then((h) => {
        if (!cancelled) setHistory(h)
      })
      .catch((err) => {
        if (!cancelled) setError(errorMessage(err))
      })
    return () => {
      cancelled = true
    }
  }, [selectedAuthorId, reloadKey])

  async function run(
    action: ModerationActionType,
    targetType: 'topic' | 'comment' | 'user',
    targetId: number,
  ) {
    if (!target) return
    setBusy(true)
    setError(null)
    try {
      await applyModerationAction({
        action,
        targetType,
        targetId,
        reason: reason.trim(),
        ...(action === 'suspend' ? { days: Number(days) } : {}),
      })
      setReason('')
      onChanged()
      setReloadKey((k) => k + 1)
      await load(selected ?? target)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const content = selected
  const author = content?.author
  const suspended =
    author?.suspendedUntil != null && new Date(author.suspendedUntil) > new Date()
  const disabled = busy || reason.trim() === ''

  return (
    <Sheet open={target !== null} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>Détail du contenu</SheetTitle>
          <SheetDescription>
            {content && `${targetLabels[content.targetType]} de ${content.author.displayName}`}
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-col gap-4 px-4 pb-4">
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <section className="flex flex-col gap-2">
            <h3 className="text-sm font-semibold">Fil de discussion</h3>
            {thread === null ? (
              <Skeleton className="h-24 w-full" />
            ) : (
              [thread.topic, ...thread.comments].map((item) => {
                const isSelected =
                  item.targetType === content?.targetType && item.targetId === content?.targetId
                return (
                  <button
                    key={`${item.targetType}-${item.targetId}`}
                    type="button"
                    onClick={() => setSelected(item)}
                    className={`rounded-md border p-3 text-left text-sm ${
                      isSelected ? 'border-brand bg-brand/5' : ''
                    }`}
                  >
                    <div className="mb-1 flex items-center gap-2">
                      <span className="font-medium">{item.author.displayName}</span>
                      <StatusBadge status={item.status} />
                      <span className="text-muted-foreground">
                        {formatDateTime(item.createdAt)}
                      </span>
                    </div>
                    {item.title && <div className="font-medium">{item.title}</div>}
                    <div className="whitespace-pre-wrap">{item.body}</div>
                  </button>
                )
              })
            )}
          </section>

          {content && (
            <section className="flex flex-col gap-3">
              <h3 className="text-sm font-semibold">Actions</h3>
              <div className="flex flex-col gap-2">
                <Label htmlFor="moderation-reason">Motif</Label>
                <Input
                  id="moderation-reason"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </div>
              <div className="flex flex-wrap gap-2">
                {content.status === 'visible' && (
                  <Button
                    variant="outline"
                    disabled={disabled}
                    onClick={() => run('hide', content.targetType, content.targetId)}
                  >
                    Masquer
                  </Button>
                )}
                {content.status !== 'deleted' && (
                  <Button
                    variant="destructive"
                    disabled={disabled}
                    onClick={() => run('delete', content.targetType, content.targetId)}
                  >
                    Supprimer
                  </Button>
                )}
                {content.restorable && (
                  <Button
                    variant="outline"
                    disabled={disabled}
                    onClick={() => run('restore', content.targetType, content.targetId)}
                  >
                    Rétablir
                  </Button>
                )}
                <Button
                  variant="outline"
                  disabled={disabled}
                  onClick={() => run('dismiss_reports', content.targetType, content.targetId)}
                >
                  Ignorer les signalements
                </Button>
              </div>
              <div className="flex flex-wrap items-end gap-2">
                {suspended ? (
                  <Button
                    variant="outline"
                    disabled={disabled}
                    onClick={() => run('unsuspend', 'user', content.author.id)}
                  >
                    Lever la suspension
                  </Button>
                ) : (
                  <>
                    <div className="flex flex-col gap-2">
                      <Label htmlFor="moderation-days">Jours</Label>
                      <Input
                        id="moderation-days"
                        type="number"
                        min={1}
                        max={365}
                        className="w-24"
                        value={days}
                        onChange={(e) => setDays(e.target.value)}
                      />
                    </div>
                    <Button
                      variant="destructive"
                      disabled={disabled || !(Number(days) >= 1)}
                      onClick={() => run('suspend', 'user', content.author.id)}
                    >
                      Suspendre l'auteur
                    </Button>
                  </>
                )}
              </div>
            </section>
          )}

          {history && history.user.id === author?.id && (
            <section className="flex flex-col gap-2">
              <h3 className="text-sm font-semibold">Historique du membre</h3>
              <p className="text-sm text-muted-foreground">
                {history.user.displayName} (@{history.user.username}) :{' '}
                {history.content.length} contenu(s), {history.reports.length} signalement(s)
                {suspended && author?.suspendedUntil
                  ? `, suspendu jusqu'au ${formatDateTime(author.suspendedUntil)}`
                  : ''}
              </p>
              {history.sanctions.map((s) => (
                <div key={s.id} className="rounded-md border p-2 text-sm">
                  {actionLabels[s.action]} par {s.adminEmail ?? 'admin supprimé'} le{' '}
                  {formatDateTime(s.createdAt)}
                  {s.reason && ` : ${s.reason}`}
                </div>
              ))}
            </section>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}

export function ModerationPage() {
  const setOpenCount = useModerationStore((s) => s.setOpenCount)
  const [reports, setReports] = useState<ModerationReportGroup[] | null>(null)
  const [feed, setFeed] = useState<ModerationContent[] | null>(null)
  const [actions, setActions] = useState<ModerationAction[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [target, setTarget] = useState<ModerationContent | null>(null)

  const refresh = useCallback(() => {
    getModerationReports('open')
      .then((res) => {
        setReports(res.items)
        setOpenCount(res.openCount)
      })
      .catch((err) => setError(errorMessage(err)))
    getModerationFeed()
      .then((res) => setFeed(res.items))
      .catch((err) => setError(errorMessage(err)))
    getModerationActions()
      .then((res) => setActions(res.items))
      .catch((err) => setError(errorMessage(err)))
  }, [setOpenCount])

  useEffect(() => {
    refresh()
  }, [refresh])

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold">Modération</h1>
        <p className="text-muted-foreground">
          Signalements, contenus récents et historique des sanctions de la ruche
        </p>
      </div>

      {error && (
        <Alert variant="destructive" className="max-w-xl">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <Tabs defaultValue="reports">
        <TabsList>
          <TabsTrigger value="reports">Signalements</TabsTrigger>
          <TabsTrigger value="feed">Fil récent</TabsTrigger>
          <TabsTrigger value="history">Historique</TabsTrigger>
        </TabsList>

        <TabsContent value="reports">
          <ContentTable
            items={reports}
            onSelect={setTarget}
            extraHead="Signalements"
            extraCell={(item) => {
              const group = item as ModerationReportGroup
              return (
                <span>
                  {group.reportCount} (
                  {group.reasons
                    .map((r) => `${reasonLabels[r.reason] ?? r.reason} x${r.count}`)
                    .join(', ')}
                  )
                </span>
              )
            }}
          />
        </TabsContent>

        <TabsContent value="feed">
          <ContentTable items={feed} onSelect={setTarget} />
        </TabsContent>

        <TabsContent value="history">
          <div className="rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Date</TableHead>
                  <TableHead>Admin</TableHead>
                  <TableHead>Action</TableHead>
                  <TableHead>Cible</TableHead>
                  <TableHead>Motif</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {actions === null
                  ? Array.from({ length: 3 }, (_, i) => (
                      <TableRow key={i}>
                        <TableCell colSpan={5}>
                          <Skeleton className="h-10 w-full" />
                        </TableCell>
                      </TableRow>
                    ))
                  : actions.map((a) => (
                      <TableRow key={a.id}>
                        <TableCell className="text-muted-foreground">
                          {formatDateTime(a.createdAt)}
                        </TableCell>
                        <TableCell>{a.adminEmail ?? 'Admin supprimé'}</TableCell>
                        <TableCell>{actionLabels[a.action]}</TableCell>
                        <TableCell>
                          {targetLabels[a.targetType]} #{a.targetId}
                        </TableCell>
                        <TableCell>{a.reason}</TableCell>
                      </TableRow>
                    ))}
                {actions !== null && actions.length === 0 && (
                  <TableRow>
                    <TableCell
                      colSpan={5}
                      className="h-24 text-center text-muted-foreground"
                    >
                      Aucune action de modération
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>
        </TabsContent>
      </Tabs>

      <ContentSheet
        target={target}
        onClose={() => setTarget(null)}
        onChanged={refresh}
      />
    </div>
  )
}
