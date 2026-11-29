import { defineStore } from 'pinia'
import { api, ApiError, setCsrfToken } from '../api/client'
import { useAssistant } from './assistant'
import { useDocuments } from './documents'
import { useImport } from './import'
import { useMealPrepStore } from './mealprep'
import { useMembers } from './members'
import { useNutrition } from './nutrition'
import { usePantry } from './pantry'
import { usePlan } from './plan'
import { useProducts } from './products'
import { useRecipes } from './recipes'
import { useShopping } from './shopping'

export interface Me {
  user: { id: string; login: string; displayName: string }
  household: { id: string; name: string }
  role: 'admin' | 'member'
  csrfToken: string
}

interface Status {
  setupRequired: boolean
  mode: 'selfhost' | 'hosted'
  registration: 'closed' | 'open'
}

export const useSession = defineStore('session', {
  state: () => ({
    me: null as Me | null,
    loaded: false,
    setupRequired: false,
    // Self-service household registration; only "open" shows the sign-up link on the login page.
    registration: 'closed' as 'closed' | 'open',
    bootError: '',
  }),
  getters: {
    isAdmin: (s) => s.me?.role === 'admin',
  },
  actions: {
    clearSession() {
      this.me = null
      setCsrfToken('')
      useRecipes().$reset()
      useProducts().$reset()
      usePlan().$reset()
      useShopping().$reset()
      usePantry().$reset()
      useNutrition().$reset()
      useMealPrepStore().$reset()
      useMembers().$reset()
      useAssistant().$reset()
      useDocuments().$reset()
      useImport().$reset()
    },
    async bootstrap() {
      this.bootError = ''
      const status = await api<Status>('GET', '/auth/status')
      this.setupRequired = status.setupRequired
      this.registration = status.registration === 'open' ? 'open' : 'closed'
      try {
        await this.fetchMe()
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) throw e
        this.me = null
      }
      this.loaded = true
    },
    async fetchMe() {
      const me = await api<Me>('GET', '/auth/me')
      this.me = me
      setCsrfToken(me.csrfToken)
    },
    // After a successful sign-in the profile must load; a 401 here means the browser dropped
    // the cookie, typically a Secure cookie served over plain HTTP.
    async afterSignIn() {
      try {
        await this.fetchMe()
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) {
          throw new ApiError(0, 'cookie_not_stored', 'Session cookie was not stored by the browser')
        }
        throw e
      }
    },
    async login(login: string, password: string) {
      await api('POST', '/auth/login', { login, password })
      await this.afterSignIn()
    },
    async setup(input: { householdName: string; login: string; password: string; displayName: string }) {
      try {
        await api('POST', '/auth/setup', input)
      } catch (e) {
        if (e instanceof ApiError && e.code === 'setup_done') this.setupRequired = false
        throw e
      }
      this.setupRequired = false // setup is done server-side even if the cookie below is dropped
      await this.afterSignIn()
    },
    async acceptInvite(token: string, input: { login: string; password: string; displayName: string }) {
      await api('POST', `/auth/invitations/${encodeURIComponent(token)}/accept`, input)
      await this.afterSignIn()
    },
    // Self-service registration: 202 queues the verification e-mail; the session is set later,
    // when the person clicks the link from the message (verify below).
    async register(input: { login: string; password: string; householdName: string; displayName: string }) {
      await api('POST', '/auth/register', input)
    },
    async verify(token: string) {
      await api('POST', '/auth/verify', { token })
      // The verify response also sets the session cookies, so load the profile like after a login.
      await this.afterSignIn()
    },
    async forgot(login: string) {
      await api('POST', '/auth/forgot', { login })
    },
    async reset(token: string, newPassword: string) {
      await api('POST', '/auth/reset', { token, newPassword })
    },
    async changePassword(currentPassword: string, newPassword: string) {
      await api('POST', '/auth/password', { currentPassword, newPassword })
    },
    // The server kills every session of the account, so local state is dropped too.
    async deleteAccount(password: string) {
      await api('DELETE', '/auth/account', { password })
      this.clearSession()
    },
    async logout() {
      try {
        await api('POST', '/auth/logout')
      } finally {
        // Always drop local state, even if the request failed (expired session, network).
        this.clearSession()
      }
    },
  },
})
