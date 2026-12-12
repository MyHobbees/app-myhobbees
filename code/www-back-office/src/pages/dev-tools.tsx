import { useState, type FormEvent } from 'react'
import { Loader2, Trash2 } from 'lucide-react'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import {
  cleanupSeedAppContent,
  cleanupSeedLeads,
  seedAppContent,
  seedLeads,
  type SeedAppContentResult,
} from '@/lib/api'
import { useEnvStore } from '@/stores/env'

const DEFAULT_COUNT = 10

export function DevToolsPage() {
  // Same intent as admins.tsx surfacing its restriction at mount (it fires
  // GET /v1/admins immediately instead of waiting for a click): here there
  // is no safe idempotent GET to probe with, so this reads the client-side
  // env store (already populated by initEnv() at app load) to show the
  // restriction before any button is even clickable, rather than only
  // after a 403 comes back. The server-side APP_ENV == "stg" check in
  // SeedLeads/CleanupSeedLeads remains the actual security boundary — this
  // is UX only, and fails closed the same way the nav filter does (null or
  // non-stg both disable the page).
  const env = useEnvStore((s) => s.env)
  const isStg = env === 'stg'

  const [count, setCount] = useState(String(DEFAULT_COUNT))
  const [seeding, setSeeding] = useState(false)
  const [cleaning, setCleaning] = useState(false)
  const [seedResult, setSeedResult] = useState<{ created: number } | null>(null)
  const [cleanupResult, setCleanupResult] = useState<{ deleted: number } | null>(
    null,
  )
  const [error, setError] = useState<string | null>(null)

  const [contentEmail, setContentEmail] = useState('')
  const [contentVideoKey, setContentVideoKey] = useState('')
  const [contentSeeding, setContentSeeding] = useState(false)
  const [contentCleaning, setContentCleaning] = useState(false)
  const [contentResult, setContentResult] = useState<SeedAppContentResult | null>(
    null,
  )
  const [contentCleanup, setContentCleanup] = useState<number | null>(null)
  const [contentError, setContentError] = useState<string | null>(null)

  async function onSeedContent(e: FormEvent) {
    e.preventDefault()
    setContentSeeding(true)
    setContentError(null)
    setContentResult(null)
    setContentCleanup(null)
    try {
      setContentResult(
        await seedAppContent({
          email: contentEmail.trim(),
          videoKey: contentVideoKey.trim(),
        }),
      )
    } catch (err) {
      setContentError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setContentSeeding(false)
    }
  }

  async function onCleanupContent() {
    setContentCleaning(true)
    setContentError(null)
    setContentResult(null)
    setContentCleanup(null)
    try {
      const result = await cleanupSeedAppContent()
      setContentCleanup(Object.values(result).reduce((a, b) => a + b, 0))
    } catch (err) {
      setContentError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setContentCleaning(false)
    }
  }

  async function onSeed(e: FormEvent) {
    e.preventDefault()
    setSeeding(true)
    setError(null)
    setSeedResult(null)
    setCleanupResult(null)
    try {
      const result = await seedLeads(Number(count))
      setSeedResult(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setSeeding(false)
    }
  }

  async function onCleanup() {
    setCleaning(true)
    setError(null)
    setSeedResult(null)
    setCleanupResult(null)
    try {
      const result = await cleanupSeedLeads()
      setCleanupResult(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erreur inconnue')
    } finally {
      setCleaning(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold">Outils dev</h1>
        <p className="text-muted-foreground">
          Peuple la base de données de staging avec des données de test
        </p>
      </div>

      <Card className="max-w-xl">
        <CardHeader>
          <CardTitle>Leads de test</CardTitle>
          <CardDescription>
            Insère directement des lignes dans la table <code>leads</code>,
            reconnaissables par leur email au format{' '}
            <code>seed-&lt;n&gt;@example.test</code>, pour peupler la page
            Inscriptions.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {!isStg && (
            <Alert variant="destructive">
              <AlertTitle>Indisponible hors staging</AlertTitle>
              <AlertDescription>
                Cette page n'a d'effet qu'en environnement stg ; l'API
                refusera toute tentative de seed ou de nettoyage ailleurs.
              </AlertDescription>
            </Alert>
          )}

          <form onSubmit={onSeed} className="flex items-end gap-2">
            <div className="flex flex-col gap-2">
              <Label htmlFor="seed-count">Quantité</Label>
              <Input
                id="seed-count"
                type="number"
                min={1}
                max={100}
                value={count}
                onChange={(e) => setCount(e.target.value)}
                disabled={!isStg}
                className="w-24"
              />
            </div>
            <Button type="submit" disabled={seeding || !isStg}>
              {seeding && <Loader2 className="animate-spin" />}
              {seeding ? 'Génération en cours…' : 'Seeder'}
            </Button>
          </form>

          {seedResult && (
            <p className="text-sm text-muted-foreground">
              ✓ {seedResult.created} leads de test créées
            </p>
          )}

          <Separator />

          <div>
            <Button
              variant="outline"
              onClick={onCleanup}
              disabled={cleaning || !isStg}
              className="border-destructive/40 text-destructive hover:bg-destructive/10 hover:text-destructive"
            >
              {cleaning ? <Loader2 className="animate-spin" /> : <Trash2 />}
              {cleaning ? 'Suppression en cours…' : 'Nettoyer les leads de test'}
            </Button>
          </div>

          {cleanupResult && (
            <p className="text-sm text-muted-foreground">
              ✓ {cleanupResult.deleted} leads de test supprimées
            </p>
          )}

          {error && (
            <Alert variant="destructive">
              <AlertTitle>Échec de l'opération</AlertTitle>
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
        </CardContent>
      </Card>

      <Card className="max-w-xl">
        <CardHeader>
          <CardTitle>Contenu de l'app</CardTitle>
          <CardDescription>
            Crée des tutoriels publiés (étapes, matériel, vidéo de démo) pour
            chaque box, dont « Box couture niveau 1 », et quelques sujets de la
            ruche signés par l'équipe. Avec l'email d'un utilisateur de l'app,
            ajoute aussi sa progression, une notification et une note sur la
            box qu'il a achetée. Tout est reconnaissable par le préfixe{' '}
            <code>seed</code> et nettoyable.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <form onSubmit={onSeedContent} className="flex flex-col gap-4">
            <div className="flex flex-col gap-2">
              <Label htmlFor="content-email">
                Email de l'utilisateur de l'app (optionnel)
              </Label>
              <Input
                id="content-email"
                type="email"
                value={contentEmail}
                onChange={(e) => setContentEmail(e.target.value)}
                disabled={!isStg}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="content-video-key">
                Clé S3 de la vidéo de démo (optionnel)
              </Label>
              <Input
                id="content-video-key"
                placeholder="seed/demo.mp4"
                value={contentVideoKey}
                onChange={(e) => setContentVideoKey(e.target.value)}
                disabled={!isStg}
              />
              <p className="text-xs text-muted-foreground">
                Aucun fichier n'est créé : l'objet doit déjà exister dans le
                bucket vidéo, sinon la lecture échoue.
              </p>
            </div>
            <div>
              <Button type="submit" disabled={contentSeeding || !isStg}>
                {contentSeeding && <Loader2 className="animate-spin" />}
                {contentSeeding ? 'Génération en cours…' : 'Seeder le contenu app'}
              </Button>
            </div>
          </form>

          {contentResult && (
            <p className="text-sm text-muted-foreground">
              ✓ {contentResult.tutorials} tutoriels, {contentResult.steps} étapes,{' '}
              {contentResult.topics} sujets et {contentResult.comments}{' '}
              commentaires de test créés
              {contentResult.user &&
                ` ; progression de ${contentResult.user.email} sur « ${contentResult.user.box} » (accès au catalogue : ${contentResult.user.hasAccess ? 'oui' : 'non'})`}
            </p>
          )}

          <Separator />

          <div>
            <Button
              variant="outline"
              onClick={onCleanupContent}
              disabled={contentCleaning || !isStg}
              className="border-destructive/40 text-destructive hover:bg-destructive/10 hover:text-destructive"
            >
              {contentCleaning ? <Loader2 className="animate-spin" /> : <Trash2 />}
              {contentCleaning
                ? 'Suppression en cours…'
                : 'Nettoyer le contenu app'}
            </Button>
          </div>

          {contentCleanup !== null && (
            <p className="text-sm text-muted-foreground">
              ✓ {contentCleanup} lignes de contenu de test supprimées
            </p>
          )}

          {contentError && (
            <Alert variant="destructive">
              <AlertTitle>Échec de l'opération</AlertTitle>
              <AlertDescription>{contentError}</AlertDescription>
            </Alert>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
