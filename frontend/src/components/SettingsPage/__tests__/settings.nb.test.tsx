import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { AboutYou } from '@/components/AboutYou/AboutYou'
import { AppearanceSettings } from '@/components/AppearanceSettings/AppearanceSettings'
import { ConnectionSettings } from '@/components/ConnectionSettings/ConnectionSettings'
import { ContextDocuments } from '@/components/ContextDocuments/ContextDocuments'
import { CvUpload } from '@/components/ContextDocuments/CvUpload'
import { DeliverySettings } from '@/components/DeliverySettings/DeliverySettings'
import { MatchingSettings } from '@/components/MatchingSettings/MatchingSettings'
import { ModelSettings } from '@/components/ModelSettings/ModelSettings'
import { PriceFields } from '@/components/ModelSettings/PriceFields'
import { ProfileSettings } from '@/components/ProfileSettings/ProfileSettings'
import { ReplaceKeyForm } from '@/components/ModelSettings/ReplaceKeyForm'
import { SaveResultLine } from '@/components/SettingsPage/SaveResultLine'
import { SearchSettings } from '@/components/SearchSettings/SearchSettings'
import { TODAY } from '@/helpers/__tests__/testClock'
import { SettingsLayout } from '@/components/SettingsPage/SettingsLayout'
import { SETTINGS_SECTIONS } from '@/constants/settingsSections'
import { expectNoEnglish } from '@/displayText/__tests__/findEnglishText'
import { renderNorwegian, renderNorwegianRoutes } from '@/components/LanguageProvider/__tests__/pageWithLanguage'

const CONFIG = payloadFixtures['config.snapshot']
const MODELS = payloadFixtures['models.snapshot']
const USAGE = payloadFixtures['usage.snapshot']
const PROFILE = payloadFixtures['profile.snapshot']
const CONTEXT = payloadFixtures['context.snapshot']
const GUIDANCE = payloadFixtures['guidance.snapshot']
const STATUS = payloadFixtures['status']

const SETTINGS_DATA = [
  ...CONFIG.roles.map((role) => role.label),
  ...CONFIG.targets.places,
  ...MODELS.providers.flatMap((provider) => [provider.error ?? '', ...provider.models.map((model) => model.name)]),
  PROFILE.summary,
  PROFILE.education,
  ...PROFILE.languages,
  ...PROFILE.stack,
  ...PROFILE.projects.map((project) => project.name),
  CONTEXT.about,
  ...CONTEXT.docs.map((doc) => doc.name),
  GUIDANCE.text,
  STATUS.machine,
]

type User = ReturnType<typeof userEvent.setup>

const sectionRows = SETTINGS_SECTIONS.map((section) => ({
  name: `the ${section.id} section frame`,
  render: () =>
    renderNorwegianRoutes(
      [{ path: '/app/settings/:section', element: <SettingsLayout editsDisabled={false} saveResult={undefined} renderSection={() => null} /> }],
      `/app/settings/${section.id}`,
    ),
  ready: () => screen.findByRole('navigation', { name: 'Innstillinger' }),
}))

const modelRows = [
  { name: 'the model section for a configured provider', radio: 'Anthropic' },
  { name: 'the model section for a provider without a key', radio: 'OpenRouter' },
].map(({ name, radio }) => ({
  name,
  render: () =>
    renderNorwegian(
      <ModelSettings
        config={{ ...CONFIG, model: { ...CONFIG.model, monthly_limit_usd: 3 } }}
        models={MODELS}
        usage={USAGE}
        usageTable={null}
        onSelectModel={vi.fn()}
        onReplaceKey={vi.fn()}
        onPatch={vi.fn()}
      />,
    ),
  ready: (user: User) => user.click(screen.getByRole('radio', { name: radio })),
}))

const profileRows = [
  { name: 'the profile with a CV and documents', cvName: PROFILE.cv_name, cvReadAt: PROFILE.cv_read_at, context: CONTEXT, cvError: 'cv_no_text' as const },
  { name: 'the profile with no CV and no documents', cvName: null, cvReadAt: null, context: { ...CONTEXT, docs: [] }, cvError: 'cv_parse_failed' as const },
].map(({ name, cvName, cvReadAt, context, cvError }) => ({
  name,
  render: () =>
    renderNorwegian(
      <ProfileSettings
        profile={PROFILE}
        cvUpload={<CvUpload cvName={cvName} cvReadAt={cvReadAt} today={TODAY} progress={0.4} errorCode={cvError} onUpload={vi.fn()} />}
        onUpdate={vi.fn()}
      >
        <AboutYou context={context} errorCode="context_full" onSave={vi.fn()} />
        <ContextDocuments context={context} today={TODAY} progress={undefined} errorCode="context_unreadable" onUpload={vi.fn()} onRemove={vi.fn()} />
      </ProfileSettings>,
    ),
  ready: () => screen.findByRole('heading', { name: 'Profilen din' }),
}))

const rows = [
  ...sectionRows,
  {
    name: 'a saved change with a recheck',
    render: () => renderNorwegian(<SaveResultLine result={{ kind: 'saved', recheck: { ads: 3, cost_usd: 0.12 } }} />),
    ready: () => screen.findByRole('status'),
  },
  {
    name: 'a failed change',
    render: () => renderNorwegian(<SaveResultLine result={{ kind: 'failed', message: 'tidsavbrudd' }} />),
    ready: () => screen.findByRole('status'),
  },
  {
    name: 'search with places',
    render: () => renderNorwegian(<SearchSettings config={CONFIG} onPatch={vi.fn()} />),
    ready: () => screen.findByRole('heading', { name: 'Roller' }),
  },
  {
    name: 'search without places',
    render: () => renderNorwegian(<SearchSettings config={{ ...CONFIG, targets: { ...CONFIG.targets, places: [] } }} onPatch={vi.fn()} />),
    ready: () => screen.findByRole('heading', { name: 'Roller' }),
  },
  {
    name: 'delivery and its warnings',
    render: () =>
      renderNorwegian(<DeliverySettings config={{ ...CONFIG, schedule: { ...CONFIG.schedule, times: ['03:00', '04:00'] } }} onPatch={vi.fn()} />),
    ready: async (user: User) => {
      await user.click(await screen.findByRole('checkbox', { name: 'Vis treff på denne nettsiden' }))
      expect(screen.getByRole('group', { name: 'Denne siden slutter å få oppdateringer. Slå av?' })).toBeInTheDocument()
    },
  },
  ...modelRows,
  {
    name: 'a bad price',
    render: () => renderNorwegian(<PriceFields price={CONFIG.model.price} onChange={vi.fn()} />),
    ready: async (user: User) => {
      await user.clear(await screen.findByRole('spinbutton', { name: 'Inndata' }))
      await user.tab()
      expect(screen.getByRole('alert')).toHaveTextContent('Skriv inn en pris fra 0 til')
    },
  },
  {
    name: 'a bad key',
    render: () => renderNorwegian(<ReplaceKeyForm focusOnOpen={false} onSave={vi.fn()} onCancel={vi.fn()} />),
    ready: async (user: User) => {
      await user.type(await screen.findByLabelText('Ny API-nøkkel'), 'kort')
      await user.click(screen.getByRole('button', { name: 'Lagre nøkkelen' }))
      expect(screen.getByRole('alert')).toHaveTextContent('En API-nøkkel har 12 tegn eller flere og ingen mellomrom.')
    },
  },
  ...[
    { name: 'edited guidance', guidance: GUIDANCE },
    { name: 'the default guidance', guidance: { ...GUIDANCE, is_default: true } },
  ].map(({ name, guidance }) => ({
    name,
    render: () => renderNorwegian(<MatchingSettings guidance={guidance} errorCode="guidance_empty" editsDisabled={false} onSave={vi.fn()} onReset={vi.fn()} />),
    ready: async (user: User) => {
      await user.click(await screen.findByRole('button', { name: 'Endre instruksene' }))
      expect(screen.getByRole('button', { name: 'Lukk instruksene' })).toBeInTheDocument()
    },
  })),
  ...[
    { name: 'the connection with a saved pairing', isOnline: true, isPersisted: true },
    { name: 'the connection with an offline machine and a pairing that may be cleared', isOnline: false, isPersisted: false },
  ].map(({ name, isOnline, isPersisted }) => ({
    name,
    render: () => renderNorwegian(<ConnectionSettings status={STATUS} isOnline={isOnline} isPersisted={isPersisted} today={TODAY} onUnpair={vi.fn()} />),
    ready: async (user: User) => {
      await user.click(await screen.findByRole('button', { name: 'Koble fra' }))
      expect(screen.getByRole('button', { name: 'Ja, koble fra' })).toBeInTheDocument()
    },
  })),
  ...profileRows,
  {
    name: 'appearance',
    render: () => renderNorwegian(<AppearanceSettings />),
    ready: () => screen.findByRole('group', { name: 'Språk' }),
  },
]

describe('settings in bokmål', () => {
  it.each(rows)('should show $name without English text', async ({ render, ready }) => {
    const user = userEvent.setup()
    render()

    await ready(user)

    expectNoEnglish(SETTINGS_DATA)
  })
})
