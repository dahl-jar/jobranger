import { formatDayInSentence } from '@/helpers/formatDate'
import { en, type Messages } from '@/displayText/en'

export function dayInSentence(iso: string, today: string, text: Messages = en): string {
  return formatDayInSentence(iso, today, text)
}
