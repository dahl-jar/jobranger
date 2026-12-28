import { en, type Messages } from '@/displayText/en'

export function formatCount(count: number, text: Messages = en): string {
  return count.toLocaleString(text.numbers.locale)
}
