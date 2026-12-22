<template>
  <div v-if="session" class="grid grid-cols-1 xl:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)] gap-7 items-start">
    <!-- This router -->
    <section class="card p-7 flex flex-col gap-4.5">
      <div class="flex flex-wrap items-center gap-3">
        <h2 class="type-display m-0 text-3xl">{{ t('settings.cloud.heading') }}</h2>
        <span class="chip bg-primary text-primary-fg">{{ t('settings.beta') }}</span>
      </div>
      <p v-if="!pitching" class="leading-relaxed text-text-secondary">{{ t('settings.cloud.intro') }}</p>

      <div v-if="loadingRouter" class="flex justify-center py-6"><span class="spinner" /></div>
      <p v-else-if="routerError" role="alert" class="m-0 text-sm text-danger-text">{{ routerError }}</p>

      <template v-else-if="routerCloud">
        <!-- Connected: summary -->
        <div v-if="routerCloud.status.connected && !editing" class="flex flex-col gap-3">
          <div class="flex items-center gap-2.5 p-3.5 rounded-control border-2 border-ink bg-online-wash font-semibold">
            <CheckIcon class="size-5 shrink-0 stroke-3 text-online" aria-hidden="true" />
            <span>{{ t('settings.cloud.connected', { n: routerCloud.status.poolVouchers }) }}</span>
          </div>
          <p class="m-0 text-xs text-text-muted">{{ t('settings.cloud.routerId', { id: routerCloud.status.cloudRouterId }) }}</p>
          <p v-if="routerCloud.link" class="m-0 text-sm">{{ t('settings.cloud.owner', { phone: ownerPhoneShown }) }}</p>

          <div v-if="routerCloud.status.buyButton !== 'present'" role="status" class="flex flex-col gap-3 p-3.5 rounded-control border-2 border-ink bg-amber/10 text-sm">
            <div class="flex items-start gap-2.5">
              <ExclamationTriangleIcon class="size-5 shrink-0 text-amber" aria-hidden="true" />
              <span>{{ t('settings.cloud.noButton') }}</span>
            </div>
            <div class="flex flex-wrap gap-2.5">
              <button type="button" class="btn" @click="emit('openLoginPage')">{{ t('settings.cloud.usePikroPage') }}</button>
              <button type="button" class="btn" :disabled="retryingButton" @click="retryButton">
                <span v-if="retryingButton" class="spinner spinner--sm" />
                {{ t('settings.cloud.tryAgain') }}
              </button>
            </div>
          </div>

          <div class="flex flex-wrap items-start gap-4">
            <div v-if="qr" class="size-32 shrink-0 p-2 bg-white rounded-control border-2 border-ink [&>svg]:size-full" v-html="qr" />
            <div class="flex flex-col gap-2 min-w-0 flex-1">
              <span class="font-medium">{{ t('settings.cloud.buyLink') }}</span>
              <div class="flex items-center gap-2.5">
                <code class="text-xs break-all flex-1">{{ buyLink }}</code>
                <button type="button" class="btn shrink-0" @click="copyBuyUrl">
                  {{ copied ? t('settings.cloud.copied') : t('settings.cloud.copy') }}
                </button>
              </div>
              <p class="m-0 text-xs text-text-muted">{{ t('settings.cloud.buyLinkHint') }}</p>
            </div>
          </div>
          <div class="flex flex-wrap gap-2.5">
            <button v-if="qr" type="button" class="btn" @click="printCard">
              <PrinterIcon class="size-4.5" /> {{ t('settings.cloud.printCard') }}
            </button>
            <button type="button" class="btn" :disabled="!canSetUp" @click="editing = true">{{ t('settings.cloud.changePlans') }}</button>
            <button type="button" class="btn" @click="confirmingDisconnect = true">{{ t('settings.cloud.disconnect') }}</button>
          </div>
        </div>

        <!-- Not signed in: what Cloud brings, told to the technician -->
        <div v-else-if="pitching" class="flex flex-col gap-5.5">
          <p class="m-0 text-[17px] leading-relaxed">{{ t('settings.cloud.pitch.lead') }}</p>
          <ol class="m-0 p-0 list-none flex flex-col gap-4">
            <li v-for="n in 3" :key="n" class="flex items-start gap-3.5">
              <span class="type-display inline-flex items-center justify-center size-7.5 shrink-0 rounded-full bg-ink text-primary text-[15px]">{{ n }}</span>
              <span>
                <span class="block font-bold">{{ t(`settings.cloud.pitch.step${n}Title`) }}</span>
                <span class="block mt-1 text-sm leading-relaxed text-text-secondary">{{ t(`settings.cloud.pitch.step${n}Body`) }}</span>
              </span>
            </li>
          </ol>
          <div class="flex flex-wrap gap-3">
            <a :href="whatsapp('whatsappTechnician')" target="_blank" rel="noopener noreferrer" class="btn btn-primary min-h-12.5 text-[15px]">{{ t('settings.cloud.pitch.becomeTechnician') }}</a>
            <a href="https://getpikro.com" target="_blank" rel="noopener noreferrer" class="btn">{{ t('settings.cloud.pitch.learnMore') }}</a>
          </div>
          <div class="flex flex-col gap-2 pt-4 border-t-2 border-dashed border-ink text-sm text-text-secondary">
            <p class="m-0">
              <b class="text-ink">{{ t('settings.cloud.pitch.ownerQuestion') }}</b>&#32;<a :href="whatsapp('whatsappOwner')" target="_blank" rel="noopener noreferrer" class="font-semibold underline">{{ t('settings.cloud.pitch.ownerLink') }}</a>&#32;{{ t('settings.cloud.pitch.ownerRest') }}
            </p>
            <p class="m-0">
              {{ t('settings.cloud.pitch.countries') }}&#32;<a :href="notifyEmail" class="font-semibold underline">{{ t('settings.cloud.pitch.notify') }}</a>
            </p>
          </div>
        </div>
        <!-- Setup form -->
        <form v-else class="flex flex-col gap-4" @submit.prevent="connect">
          <label class="flex flex-col gap-1">
            <span class="font-medium">{{ t('settings.cloud.ownerCountry') }}</span>
            <select v-model="ownerCountry" class="input-select" required>
              <option v-for="c in countries" :key="c.code" :value="c.code">{{ c.name }}</option>
            </select>
            <span class="text-xs text-text-muted">{{ t('settings.cloud.ownerCountryHint') }}</span>
          </label>
          <label class="flex flex-col gap-1">
            <span class="font-medium">{{ t('settings.cloud.ownerPhone') }}</span>
            <span class="join">
              <span class="inline-flex items-center px-3 border-2 border-ink rounded-control bg-ground font-mono text-sm">+{{ getCountryCallingCode(ownerCountry) }}</span>
              <input v-model="ownerPhone" class="input min-w-0" inputmode="tel" :placeholder="phoneExample" required />
            </span>
            <span v-if="ownerPhone && !phoneValid" class="text-xs text-danger-text">
              {{ t('settings.cloud.invalidPhone', { country: countryName(ownerCountry) }) }}
            </span>
            <span v-else-if="editing && !ownerPhone" class="text-xs text-danger-text">{{ t('settings.cloud.ownerPhoneAgain') }}</span>
            <span class="text-xs text-text-muted">{{ t('settings.cloud.ownerPhoneHint') }}</span>
          </label>
          <label v-if="operators.length" class="flex flex-col gap-1">
            <span class="font-medium">{{ t('settings.cloud.payoutOperator') }}</span>
            <select v-model="payoutOperator" class="input-select" required>
              <option v-if="!payoutOperator" value="" disabled />
              <option v-for="o in operators" :key="o.code" :value="o.code">{{ o.name }}</option>
            </select>
            <span class="text-xs text-text-muted">{{ t('settings.cloud.payoutOperatorHint') }}</span>
          </label>
          <p v-if="operatorsError" role="alert" class="m-0 text-xs text-danger-text">{{ operatorsError }}</p>

          <fieldset class="m-0 p-0 border-0 flex flex-col gap-2">
            <legend class="font-medium mb-2">{{ t('settings.cloud.plans') }}</legend>
            <label
              v-for="p in routerCloud.plans" :key="p.profile"
              class="flex items-center gap-2.5 select-none"
              :class="p.price ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed'"
            >
              <CheckboxRoot
                :model-value="selected.includes(p.profile)"
                :disabled="!p.price"
                class="size-5 rounded-md border-2 border-ink bg-paper flex items-center justify-center cursor-pointer data-[state=checked]:bg-ink disabled:cursor-not-allowed"
                @update:model-value="toggle(p.profile, $event === true)"
              >
                <CheckboxIndicator><CheckIcon class="size-3.5 text-paper" /></CheckboxIndicator>
              </CheckboxRoot>
              <span class="text-sm flex-1">{{ p.profile }}</span>
              <span class="text-sm font-semibold">
                {{ p.price ? `${p.price} ${currencySymbol(routerCloud.currency)}` : t('settings.cloud.noPrice') }}
              </span>
            </label>
            <p class="m-0 text-xs text-text-muted">{{ t('settings.cloud.plansHint') }}</p>
          </fieldset>

          <p v-if="!routerCloud.currency" role="alert" class="m-0 text-sm text-danger-text">{{ t('settings.cloud.noCurrency') }}</p>
          <p v-if="!canSetUp" class="m-0 text-sm text-text-secondary">{{ t('settings.cloud.signInFirst') }}</p>

          <div class="flex flex-wrap gap-2.5">
            <button
              type="submit"
              class="btn btn-primary min-h-12.5 text-[15px]"
              :disabled="!canSetUp || connecting || !selected.length || !phoneValid || (operators.length > 0 && !payoutOperator) || !routerCloud.currency"
            >
              <span v-if="connecting" class="spinner spinner--sm" />
              {{ connecting ? t('settings.cloud.connecting') : t('settings.cloud.connect') }}
            </button>
            <button v-if="editing" type="button" class="btn" :disabled="connecting" @click="editing = false">
              {{ t('settings.cloud.cancel') }}
            </button>
          </div>
        </form>

        <!-- Result of the last connect -->
        <ul v-if="result" class="m-0 p-0 list-none flex flex-col gap-2 text-sm">
          <li v-for="s in result.steps" :key="s.name" class="flex items-start gap-2.5">
            <ExclamationTriangleIcon v-if="s.warning" class="size-5 shrink-0 stroke-[2.75] text-amber" aria-hidden="true" />
            <CheckIcon v-else-if="s.ok" class="size-5 shrink-0 stroke-[2.75] text-online" aria-hidden="true" />
            <XMarkIcon v-else class="size-5 shrink-0 stroke-[2.75] text-danger-text" aria-hidden="true" />
            <span>
              {{ stepName(s.name) }}
              <span v-if="s.skipped" class="text-text-muted">({{ t('settings.cloud.alreadyDone') }})</span>
              <span v-if="s.warning" class="block text-amber">{{ s.warning }}</span>
              <span v-if="s.error" class="block text-danger-text">{{ s.error }}</span>
            </span>
          </li>
        </ul>
        <p v-if="connectError" role="alert" class="m-0 text-sm text-danger-text">{{ connectError }}</p>
      </template>
    </section>

    <!-- The technician -->
    <section class="card p-6 flex flex-col gap-4">
      <template v-if="session.signedIn">
        <div>
          <h3 class="m-0 font-bold">{{ t('settings.cloud.signedInAs', { name: session.name || session.email }) }}</h3>
          <p class="m-0 mt-1 text-sm text-text-secondary">
            {{ t('settings.cloud.sessionUntil', { date: formatDate(session.expiresAt) }) }}
          </p>
        </div>
        <p v-if="session.revoked" role="alert" class="m-0 text-sm text-danger-text">{{ t('settings.cloud.revoked') }}</p>
        <button type="button" class="btn self-start" @click="signOut">{{ t('settings.cloud.signOut') }}</button>
      </template>

      <form v-else class="flex flex-col gap-4" @submit.prevent="codeSent ? signIn() : sendCode()">
        <div>
          <h3 class="m-0 font-bold">{{ t('settings.cloud.signInTitle') }}</h3>
          <p class="m-0 mt-1 text-sm text-text-secondary">{{ t('settings.cloud.signInBody') }}</p>
        </div>
        <label class="flex flex-col gap-1">
          <span class="font-medium">{{ t('settings.cloud.email') }}</span>
          <input v-model="email" type="email" class="input" autocomplete="email" placeholder="name@example.com" :disabled="codeSent" required />
        </label>
        <label v-if="codeSent" class="flex flex-col gap-1">
          <span class="font-medium">{{ t('settings.cloud.code') }}</span>
          <input v-model="code" class="input" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required />
          <span class="text-xs text-text-muted">{{ t('settings.cloud.codeHint') }}</span>
        </label>
        <p v-if="signInError" role="alert" class="m-0 text-sm text-danger-text">{{ signInError }}</p>
        <div class="flex flex-wrap gap-2.5">
          <button type="submit" class="btn btn-ink" :disabled="busy">
            <span v-if="busy" class="spinner spinner--sm" />
            {{ codeSent ? t('settings.cloud.signIn') : t('settings.cloud.sendCode') }}
          </button>
          <button v-if="codeSent" type="button" class="btn" :disabled="busy" @click="codeSent = false; code = ''">
            {{ t('settings.cloud.otherEmail') }}
          </button>
        </div>
      </form>
    </section>

    <AppDialog v-model:open="confirmingDisconnect" :title="t('settings.cloud.disconnectTitle')">
      <p class="m-0 text-sm leading-normal text-text-secondary">{{ t('settings.cloud.disconnectBody') }}</p>
      <p v-if="disconnectError" role="alert" class="m-0 mt-3 text-sm text-danger-text">{{ disconnectError }}</p>
      <div class="flex justify-end gap-2.5 mt-6">
        <button type="button" class="btn" @click="confirmingDisconnect = false">{{ t('settings.cloud.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="disconnecting" @click="disconnect">
          <span v-if="disconnecting" class="spinner spinner--sm" />
          {{ t('settings.cloud.disconnect') }}
        </button>
      </div>
    </AppDialog>
  </div>

  <div v-else class="flex justify-center py-10"><span class="spinner" /></div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckboxIndicator, CheckboxRoot } from 'reka-ui'
import { PrinterIcon, CheckIcon, ExclamationTriangleIcon, XMarkIcon } from '@heroicons/vue/24/outline'
import { useRoutersStore } from '@/stores/routers'
import {
  getCloudSession, sendCloudCode, signInToCloud, signOutOfCloud,
  getRouterCloud, connectRouterToCloud, getCloudPayoutOperators, addCloudBuyButton, disconnectRouterFromCloud, hotspotPreflight,
  type CloudSession, type RouterCloud, type CloudPayoutOperators, type CloudConnectResult,
} from '@/api'
import AppDialog from '@/components/AppDialog.vue'
import { qrSvg } from '@/utils/voucherTemplates/qr'
import { printHtml } from '@/utils/vouchers'
import { currencySymbol } from '@/utils/currencies'
import { cloudCardHtml } from '@/utils/cloudCard'
import { getCountryCallingCode, getExampleNumber, parsePhoneNumberFromString, type CountryCode } from 'libphonenumber-js'
import examples from 'libphonenumber-js/mobile/examples'

const emit = defineEmits<{ openLoginPage: [] }>()

const { t, locale } = useI18n()
const store = useRoutersStore()

// Pikro's backend names the Cloud steps in English; this is each one's translation key.
const stepKeys: Record<string, string> = {
  'Turn on automatic time': 'clock',
  'Register with Pikro Cloud': 'register',
  'Check the router allows downloads': 'downloads',
  'Install the security certificate': 'certificate',
  'Install the sync script': 'script',
  'Add the buy button to the login page': 'buyButton',
  'First sync with Pikro Cloud': 'firstSync',
  'Turn on the cleanup of used tickets': 'cleanup',
}
const stepName = (name: string) => (stepKeys[name] ? t(`settings.cloud.steps.${stepKeys[name]}`) : name)
const errorText = (e: any, fallback: string) => e?.response?.data?.error ?? e?.message ?? fallback
const formatDate = (iso?: string) =>
  iso ? new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium' }).format(new Date(iso)) : ''

// Technician session
const session = ref<CloudSession | null>(null)
const email = ref('')
const code = ref('')
const codeSent = ref(false)
const busy = ref(false)
const signInError = ref('')

async function loadSession() {
  try {
    session.value = await getCloudSession()
  } catch (e: any) {
    session.value = { signedIn: false }
    signInError.value = errorText(e, t('settings.cloud.failed'))
  }
}

async function sendCode() {
  busy.value = true
  signInError.value = ''
  try {
    await sendCloudCode(email.value.trim())
    codeSent.value = true
  } catch (e: any) {
    signInError.value = errorText(e, t('settings.cloud.failed'))
  } finally {
    busy.value = false
  }
}

async function signIn() {
  busy.value = true
  signInError.value = ''
  try {
    session.value = await signInToCloud(email.value.trim(), code.value)
    codeSent.value = false
    code.value = ''
  } catch (e: any) {
    signInError.value = errorText(e, t('settings.cloud.failed'))
  } finally {
    busy.value = false
  }
}

async function signOut() {
  session.value = await signOutOfCloud()
}

const ownerPhoneShown = computed(() => {
  const phone = routerCloud.value?.link?.ownerPhone ?? ''
  return parsePhoneNumberFromString(phone)?.formatInternational() ?? phone
})
const canSetUp = computed(() => !!session.value?.signedIn && !session.value.revoked)
// Nobody signed in and the router not on Cloud: the page tells what Cloud brings.
const pitching = computed(() => !!session.value && !canSetUp.value && !routerCloud.value?.status.connected)
const whatsapp = (key: string) => `https://wa.me/22892772197?text=${encodeURIComponent(t(`settings.cloud.pitch.${key}`))}`
const notifyEmail = computed(() => `mailto:gsotongbe@gmail.com?subject=${encodeURIComponent(t('settings.cloud.pitch.notifySubject'))}&body=${encodeURIComponent(t('settings.cloud.pitch.notifyBody'))}`)

// This router
const routerCloud = ref<RouterCloud | null>(null)
const loadingRouter = ref(false)
const routerError = ref('')
const editing = ref(false)
// The WiFi's country: its owner is paid, and its customers pay, with a number of this country.
const WIFI_COUNTRY_KEY = 'pikro.cloud.wifiCountry'
// The countries Pikro Cloud sells in.
const WIFI_COUNTRIES: CountryCode[] = ['TG', 'BJ', 'CM', 'CG', 'CI', 'GA', 'SN']
function lastWifiCountry(): CountryCode {
  const last = localStorage.getItem(WIFI_COUNTRY_KEY) as CountryCode
  return WIFI_COUNTRIES.includes(last) ? last : 'TG'
}
const ownerCountry = ref<CountryCode>(lastWifiCountry())
// Typed without the country code, which comes from ownerCountry; a number
// typed with its own +code is kept as typed.
const ownerPhone = ref('')
const parsedPhone = computed(() => parsePhoneNumberFromString(ownerPhone.value, ownerCountry.value))
const phoneValid = computed(() => !!parsedPhone.value?.isValid() && parsedPhone.value.country === ownerCountry.value)
const phoneExample = computed(() => fakeNumber(getExampleNumber(ownerCountry.value, examples)?.formatNational() ?? ''))
// "90 11 23 45" -> "90 00 00 00": the library's examples may be real numbers,
// so only the first group (the prefix) is kept.
const fakeNumber = (s: string) => s.replace(/(\s.*)/, rest => rest.replace(/\d/g, '0'))

const countryName = (code: string) => new Intl.DisplayNames([locale.value], { type: 'region' }).of(code) ?? code
const countries = computed(() => WIFI_COUNTRIES.map(code => ({ code, name: countryName(code) })))

// The operators the owner can be paid on, from Cloud, once the phone is valid.
const operators = ref<CloudPayoutOperators['operators']>([])
const payoutOperator = ref('')
const operatorsError = ref('')
watch(() => (phoneValid.value && canSetUp.value ? parsedPhone.value!.number : ''), async phone => {
  operators.value = []
  payoutOperator.value = ''
  operatorsError.value = ''
  if (!phone) return
  try {
    const found = await getCloudPayoutOperators(phone)
    if (phone !== parsedPhone.value?.number) return
    operators.value = found.operators
    const saved = routerCloud.value?.link?.payoutOperator ?? ''
    payoutOperator.value = [saved, found.suggested].find(code => found.operators.some(o => o.code === code)) ?? ''
  } catch (e: any) {
    operatorsError.value = errorText(e, t('settings.cloud.failed'))
  }
})
const selected = ref<string[]>([])
const connecting = ref(false)
const connectError = ref('')
const result = ref<CloudConnectResult | null>(null)

function toggle(profile: string, on: boolean) {
  selected.value = on ? [...selected.value, profile] : selected.value.filter(p => p !== profile)
}

async function loadRouter() {
  if (!store.activeId) return
  loadingRouter.value = true
  routerError.value = ''
  result.value = null
  editing.value = false
  try {
    routerCloud.value = await getRouterCloud(store.activeId)
    // The hotspot's own address, like the login page's buy button.
    const address = (await hotspotPreflight(store.activeId).catch(() => null))?.hotspotAddress
    loginUrl.value = address ? `http://${address}/login` : ''
    // "Change plans" starts from the last connect, when this computer made it.
    const link = routerCloud.value.link
    const priced = routerCloud.value.plans.filter(p => p.price).map(p => p.profile)
    selected.value = link ? priced.filter(p => link.profiles.includes(p)) : priced
    const saved = link ? parsePhoneNumberFromString(link.ownerPhone) : undefined
    if (saved?.country && WIFI_COUNTRIES.includes(saved.country)) ownerCountry.value = saved.country
    ownerPhone.value = saved ? saved.formatNational() : ''
  } catch (e: any) {
    routerError.value = errorText(e, t('settings.cloud.failed'))
  } finally {
    loadingRouter.value = false
  }
}

// The buy link for the QR code and the copy button. It carries the hotspot's
// login page, so after paying, "Se connecter au WiFi" can log the guest in;
// the login page's own button passes it from the router instead.
const loginUrl = ref('')
const buyLink = computed(() => {
  const url = routerCloud.value?.status.buyUrl ?? ''
  return url && loginUrl.value ? `${url}?login=${encodeURIComponent(loginUrl.value)}` : url
})

const qr = ref('')
watch(buyLink, async url => {
  qr.value = url ? await qrSvg(url, 256) : ''
})

async function printCard() {
  printHtml(await cloudCardHtml(store.active()?.hotspotSettings?.hotspotName ?? '', buyLink.value))
}

const copied = ref(false)
async function copyBuyUrl() {
  await navigator.clipboard.writeText(buyLink.value)
  copied.value = true
  setTimeout(() => (copied.value = false), 2000)
}

const retryingButton = ref(false)
async function retryButton() {
  if (!store.activeId) return
  retryingButton.value = true
  try {
    const step = await addCloudBuyButton(store.activeId)
    await loadRouter()
    result.value = { steps: [step], vouchers: 0, cloudRouterId: '' }
  } catch (e: any) {
    connectError.value = errorText(e, t('settings.cloud.failed'))
  } finally {
    retryingButton.value = false
  }
}

async function connect() {
  if (!store.activeId) return
  connecting.value = true
  connectError.value = ''
  result.value = null
  try {
    result.value = await connectRouterToCloud(store.activeId, parsedPhone.value!.number, selected.value, payoutOperator.value)
    localStorage.setItem(WIFI_COUNTRY_KEY, ownerCountry.value)
    if (result.value.steps.every(s => s.ok)) {
      const kept = result.value
      await loadRouter()
      result.value = kept
    }
  } catch (e: any) {
    connectError.value = errorText(e, t('settings.cloud.failed'))
    if (e?.response?.status === 401) await loadSession()
  } finally {
    connecting.value = false
  }
}

const confirmingDisconnect = ref(false)
const disconnecting = ref(false)
const disconnectError = ref('')

async function disconnect() {
  if (!store.activeId) return
  disconnecting.value = true
  disconnectError.value = ''
  try {
    const { cloudNotified } = await disconnectRouterFromCloud(store.activeId)
    confirmingDisconnect.value = false
    await loadRouter()
    if (!cloudNotified) connectError.value = t('settings.cloud.disconnectNotNotified')
  } catch (e: any) {
    disconnectError.value = errorText(e, t('settings.cloud.failed'))
  } finally {
    disconnecting.value = false
  }
}

loadSession()
watch(() => store.activeId, loadRouter, { immediate: true })
</script>
