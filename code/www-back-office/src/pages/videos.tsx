import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { VideoUploader } from '@/components/video-uploader'

export function VideosPage() {
  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold">Vidéos</h1>
        <p className="text-muted-foreground">
          Envoie la vidéo d’un tuto sans passer par la console AWS
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Nouvelle vidéo</CardTitle>
          <CardDescription>
            La vidéo est servie telle quelle : prévois un MP4 prêt à diffuser
          </CardDescription>
        </CardHeader>
        <CardContent>
          <VideoUploader />
        </CardContent>
      </Card>
    </div>
  )
}
