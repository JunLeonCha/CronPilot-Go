import { Clock3, Globe2, History, LayoutDashboard } from 'lucide-react'
export type View = 'overview' | 'schedules' | 'history' | 'domains'
export const views: { id: View; label: string; icon: typeof Clock3; description: string }[] = [
  {
    id: 'overview',
    label: 'Vue d’ensemble',
    icon: LayoutDashboard,
    description: 'Tout se déroule comme prévu. Gardez le cap sur vos automatisations.',
  },
  {
    id: 'schedules',
    label: 'Tâches planifiées',
    icon: Clock3,
    description: 'Des requêtes au bon moment, sans avoir à y penser.',
  },
  {
    id: 'history',
    label: 'Historique',
    icon: History,
    description: 'Chaque appel, chaque tentative. Rien ne vous échappe.',
  },
  {
    id: 'domains',
    label: 'Destinations',
    icon: Globe2,
    description: 'Vérifiez vos domaines pour leur envoyer des requêtes en toute confiance.',
  },
]
export const initialView = (): View =>
  views.find((v) => `#${v.id}` === window.location.hash)?.id || 'overview'
