import axios from 'axios'
import type { GuestPages } from '@/views/hotspot/settings/loginPageTemplates'
import type {
  RouterProfile, NewRouterProfile,
  NewHotspotUser, UpdateHotspotUser,
  ProfileMeta, HotspotSettings, LoginPageSettings,
  CleanupSchedulerStatus, HotspotProfileParams,
  PreflightResult, SetupResult, TeardownResult,
  DiscoveredDevice, SalesData, NewHotspotUsersBatch, BatchCreateResult,
} from './types'

export type * from './types'

const api = axios.create({ baseURL: '/api' })

export interface UpdateStatus {
  current: string
  latest: string
  available: boolean
  error?: string
}

/** Whether a newer Pikro release is out; `refresh` skips the day-long cache. */
export const getUpdateStatus = (refresh = false) =>
  api.get<UpdateStatus>('/update', { params: refresh ? { refresh: 1 } : {} }).then(r => r.data)

export const getAppVersion = () =>
  api.get<{ version: string }>('/version').then(r => r.data.version)

// Routers
export const listRouters = () =>
  api.get<RouterProfile[]>('/routers').then(r => r.data)

export const addRouter = (profile: NewRouterProfile) =>
  api.post<{ id: string }>('/routers', profile).then(r => r.data)

export interface UpdateRouterProfile {
  name: string
  host: string
  port: number
  username: string
  password?: string
  useTls: boolean
  hotspotSettings?: {
    hotspotName: string
    currency: string
  }
}

export const updateRouter = (id: string, profile: UpdateRouterProfile) =>
  api.patch(`/routers/${id}`, profile)

export const deleteRouter = (id: string) =>
  api.delete(`/routers/${id}`)

export const testRouter = (id: string) =>
  api.get<{ ok: boolean }>(`/routers/${id}/test`).then(r => r.data)

// System
export const getSystemResource = (id: string) =>
  api.get<Record<string, string>>(`/routers/${id}/system/resource`).then(r => r.data)

export const getWanIP = (id: string) =>
  api.get<{ ip: string }>(`/routers/${id}/system/wan-ip`).then(r => r.data.ip)

export const getInterfaceTraffic = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/system/traffic`).then(r => r.data)

export const getSystemClock = (id: string) =>
  api.get<Record<string, string>>(`/routers/${id}/system/clock`).then(r => r.data)

export interface PollSnapshot {
  resource: Record<string, string>
  traffic: Record<string, string>[]
  addresses: Record<string, string>[]
  clock: Record<string, string>
  interfaces: Record<string, string>[]
  wanInterface: string
  hotspotInterfaces: string[]
  bridgePorts: Record<string, string>
}

export const getPollSnapshot = (id: string) =>
  api.get<PollSnapshot>(`/routers/${id}/system/poll`).then(r => r.data)

export const getSystemLogs = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/system/logs`).then(r => r.data)

export const getDHCPLeases = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/system/dhcp-leases`).then(r => r.data)

export interface DHCPServer {
  name: string
  interface: string
  leaseTime: string
  disabled: boolean
  ranges: string
  size: number
}

export const getDHCPServers = (id: string) =>
  api.get<DHCPServer[]>(`/routers/${id}/system/dhcp-servers`).then(r => r.data)

export interface MikhmonMigrationResult {
  usersScanned: number
  usersUnused: number
  usersConverted: number
  usersSkipped: number
  profilesScanned: number
  profilesConverted: number
  schedulersRemoved: number
  scriptsRemoved: number
  cleanupInstalled: boolean
}

export const migrateFromMikhmon = (id: string) =>
  api.post<MikhmonMigrationResult>(`/routers/${id}/hotspot/migrate-mikhmon`).then(r => r.data)

// Hotspot users
export const listHotspotUsers = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/hotspot/users`).then(r => r.data)

/** Users plus how many unsold Pikro Cloud vouchers the backend left out. */
export const listHotspotUsersWithCloudCount = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/hotspot/users`).then(r => ({
    users: r.data,
    cloudVouchers: Number(r.headers['x-pikro-cloud-vouchers'] ?? 0),
  }))

export const listHotspotActive = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/hotspot/active`).then(r => r.data)

export const listHotspotHosts = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/hotspot/hosts`).then(r => r.data)

export const listHotspotProfiles = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/hotspot/profiles`).then(r => r.data)

export const listAddressPools = (id: string) =>
  api.get<Record<string, string>[]>(`/routers/${id}/address-pools`).then(r => r.data)

// Creates a chunk of vouchers in one call and records them as one sales batch.
export const createHotspotUsersBatch = (id: string, batch: NewHotspotUsersBatch) =>
  api.post<{ results: BatchCreateResult[] }>(`/routers/${id}/hotspot/users/batch`, batch).then(r => r.data.results)

export const createHotspotUser = (id: string, user: NewHotspotUser) =>
  api.post(`/routers/${id}/hotspot/users`, user).then(r => r.data)

export const updateHotspotUser = (id: string, userID: string, user: UpdateHotspotUser) =>
  api.patch(`/routers/${id}/hotspot/users/${userID}`, user)

export const toggleHotspotUser = (id: string, userID: string, disabled: boolean) =>
  api.post(`/routers/${id}/hotspot/users/${userID}/toggle`, { disabled })

export const getProfileMetas = (id: string) =>
  api.get<Record<string, ProfileMeta>>(`/routers/${id}/hotspot/profile-metas`).then(r => r.data)

export const deleteHotspotUser = (routerId: string, userId: string) =>
  api.delete(`/routers/${routerId}/hotspot/users/${userId}`)

export const disconnectHotspotActive = (routerId: string, sessionId: string) =>
  api.delete(`/routers/${routerId}/hotspot/active/${sessionId}`)

// Hotspot settings
export const getHotspotSettings = (id: string) =>
  api.get<HotspotSettings>(`/routers/${id}/hotspot/settings`).then(r => r.data)

export const putHotspotSettings = (id: string, s: HotspotSettings) =>
  api.put<HotspotSettings>(`/routers/${id}/hotspot/settings`, s).then(r => r.data)

export interface UploadLoginPagePayload extends LoginPageSettings {
  html: string
  logoutHtml?: string
  statusHtml?: string
  redirectHtml?: string
  aloginHtml?: string
  css?: string
  md5Js?: string
}

export const uploadLoginPage = (id: string, p: UploadLoginPagePayload) =>
  api.put(`/routers/${id}/hotspot/login-page`, p).then(r => r.data)

export const getLoginPageHTML = (id: string) =>
  api.get<{ html: string }>(`/routers/${id}/hotspot/login-page`).then(r => r.data.html)

// Cleanup scheduler
export const getCleanupScheduler = (id: string) =>
  api.get<CleanupSchedulerStatus>(`/routers/${id}/hotspot/cleanup`).then(r => r.data)

export const putCleanupScheduler = (id: string, enabled: boolean, interval: string) =>
  api.put<CleanupSchedulerStatus>(`/routers/${id}/hotspot/cleanup`, { enabled, interval }).then(r => r.data)

// Hotspot profiles
export const createHotspotProfile = (id: string, p: HotspotProfileParams) =>
  api.post(`/routers/${id}/hotspot/profiles`, p).then(r => r.data)

export const updateHotspotProfile = (id: string, profileId: string, p: HotspotProfileParams) =>
  api.patch(`/routers/${id}/hotspot/profiles/${profileId}`, p)

export const deleteHotspotProfile = (id: string, profileId: string, profileName?: string) =>
  api.delete(`/routers/${id}/hotspot/profiles/${profileId}`, { data: { name: profileName } })

// Hotspot setup
export const hotspotPreflight = (id: string) =>
  api.get<PreflightResult>(`/routers/${id}/hotspot/preflight`).then(r => r.data)

export interface DHCPCheckResult {
  exists: boolean
  subnet?: string
}

export const checkExistingDHCP = (id: string, iface: string) =>
  api.get<DHCPCheckResult>(`/routers/${id}/hotspot/dhcp-check`, { params: { iface } }).then(r => r.data)

export const setupHotspot = (id: string, body: {
  lanIface: string
  wanIface: string
  subnet: string
  hotspotName: string
  extension?: string
  newBridgeName?: string
  bridgePorts?: string[]
  cleanupInterval?: string
  pages: GuestPages
}) =>
  api.post<SetupResult>(`/routers/${id}/hotspot/setup`, body).then(r => r.data)

export const teardownHotspot = (id: string) =>
  api.delete<TeardownResult>(`/routers/${id}/hotspot/setup`).then(r => r.data)

// Sales ledger
export const getSalesLedger = (id: string, year: number) =>
  api.get<SalesData>(`/routers/${id}/sales`, { params: { year } }).then(r => r.data)

// Discovery
export const discoverRouters = () =>
  api.get<DiscoveredDevice[]>('/discover').then(r => r.data)

// Speed test
export interface CheckStep {
  key: 'cable' | 'gateway' | 'internet' | 'dns'
  state: 'ok' | 'fail' | 'skip'
  target: string
  reason?: 'noRoute' | 'noLink'
  rttMs?: number
  via?: string
}

export interface InternetCheck {
  checkedAt: string
  steps: CheckStep[]
}

export const getInternetCheck = (id: string) =>
  api.get<InternetCheck>(`/routers/${id}/tools/internet-check`).then(r => r.data)

export const switchToPublicDNS = (id: string) =>
  api.post(`/routers/${id}/tools/public-dns`).then(r => r.data)

export interface RouterClock {
  utc: string
  local: string
  ntpEnabled: boolean
  ntpServers: string
}

export const getRouterClock = (id: string) =>
  api.get<RouterClock>(`/routers/${id}/tools/clock`).then(r => r.data)

export const enableAutoTime = (id: string) =>
  api.post(`/routers/${id}/tools/clock/auto`).then(r => r.data)

export interface UpdateInfo {
  installed: string
  latest: string
  channel: string
  status: string
  available: boolean
}

export const checkUpdates = (id: string) =>
  api.get<UpdateInfo>(`/routers/${id}/tools/updates`).then(r => r.data)

export const rebootRouter = (id: string) =>
  api.post(`/routers/${id}/tools/reboot`).then(r => r.data)

export const runSpeedTest = (id: string, target = '10') =>
  api.post<Record<string, string>>(`/routers/${id}/speedtest`, { target }).then(r => r.data)

// Pikro Cloud (opt-in, certified technicians)
export interface CloudSession {
  signedIn: boolean
  email?: string
  name?: string
  expiresAt?: string
  revoked?: boolean
}

export const getCloudSession = () =>
  api.get<CloudSession>('/cloud/session').then(r => r.data)

export const sendCloudCode = (email: string) =>
  api.post('/cloud/code', { email })

export const signInToCloud = (email: string, code: string) =>
  api.post<CloudSession>('/cloud/session', { email, code }).then(r => r.data)

export const signOutOfCloud = () =>
  api.delete<CloudSession>('/cloud/session').then(r => r.data)

export interface RouterCloud {
  status: {
    connected: boolean
    cloudRouterId: string
    poolVouchers: number
    hardwareId: string
    routerOsVersion: string
    hasHotspot: boolean
    /** The page guests open before logging in; "" when not connected. */
    buyUrl: string
    /** "unknown": the login page can't be read completely. */
    buyButton: 'present' | 'missing' | 'unknown'
  }
  plans: { profile: string; price: number }[]
  currency: string
  /** The owner's number and plans chosen at the last connect from this computer; null otherwise. */
  link: { ownerPhone: string; profiles: string[]; payoutOperator?: string } | null
}

export interface CloudStep { name: string; ok: boolean; error?: string; skipped?: boolean; warning?: string }

export interface CloudConnectResult {
  steps: CloudStep[]
  vouchers: number
  cloudRouterId: string
}

export const getRouterCloud = (id: string) =>
  api.get<RouterCloud>(`/routers/${id}/cloud`).then(r => r.data)

export const connectRouterToCloud = (id: string, ownerPhone: string, profiles: string[], payoutOperator: string) =>
  api.post<CloudConnectResult>(`/routers/${id}/cloud`, { ownerPhone, profiles, payoutOperator }).then(r => r.data)

export interface CloudPayoutOperators {
  operators: { code: string; name: string }[]
  /** "" when Cloud can't tell from the number. */
  suggested: string
}

export const getCloudPayoutOperators = (phone: string) =>
  api.get<CloudPayoutOperators>('/cloud/payout-operators', { params: { phone } }).then(r => r.data)

export const addCloudBuyButton = (id: string) =>
  api.post<CloudStep>(`/routers/${id}/cloud/button`).then(r => r.data)

/** cloudNotified is false when Cloud couldn't be reached: the router is clean, but Cloud keeps selling its vouchers until it notices the router stopped syncing. */
export const disconnectRouterFromCloud = (id: string) =>
  api.delete<{ cloudNotified: boolean }>(`/routers/${id}/cloud`).then(r => r.data)
