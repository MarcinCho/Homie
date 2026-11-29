<script setup lang="ts">
import { useDisplay, useTheme } from 'vuetify'
import { useRoute, useRouter } from 'vue-router'
import { useSession } from '../stores/session'
import { useNotice } from '../stores/notice'
import { t } from '../messages'
import { loadChoice, PALETTES, saveChoice, themeName, type Choice, type PaletteId } from '../theme'
import { initial } from '../today'
import { computed, ref, watch } from 'vue'
import BrandLogo from '../components/BrandLogo.vue'

const { mdAndUp, lgAndUp } = useDisplay()
const theme = useTheme()
const session = useSession()
const notice = useNotice()
const router = useRouter()
const route = useRoute()
// The account menu stays open while picking colours, but closes once one of its links opens a page.
const menuOpen = ref(false)
const foodMenuOpen = ref(false)
watch(() => route.fullPath, () => {
  menuOpen.value = false
  foodMenuOpen.value = false
})

// Moduł „Jedzenie": wszystkie istniejące ekrany jedzeniowe.
const foodItems = [
  { title: t.navRecipes, icon: 'mdi-book-open-variant-outline', to: { name: 'recipes' } },
  { title: t.navPlan, icon: 'mdi-calendar-week-outline', to: { name: 'plan' } },
  { title: t.navShopping, icon: 'mdi-cart-outline', to: { name: 'shopping' } },
  { title: t.navPantry, icon: 'mdi-fridge-outline', to: { name: 'pantry' } },
  { title: t.navPrep, icon: 'mdi-pot-steam-outline', to: { name: 'prep' } },
  { title: t.navProducts, icon: 'mdi-food-apple-outline', to: { name: 'products' } },
]

// Widoki szczegółów (przepis, edycja, import, produkty) również podświetlają sekcję Jedzenie.
const inFood = computed(() => {
  const name = route.name as string | undefined
  if (!name) return false
  return name.startsWith('recipe') || name.startsWith('product') || ['plan', 'shopping', 'pantry', 'prep'].includes(name)
})

// Moduł „Dokumenty": lista i widoki szczegółów podświetlają tę samą sekcję.
const inDocuments = computed(() => {
  const name = route.name as string | undefined
  return name !== undefined && name.startsWith('document')
})

const home = { title: t.navToday, icon: 'mdi-home-variant-outline', active: 'mdi-home-variant', to: { name: 'home' } }
const documents = { title: t.navDocuments, icon: 'mdi-folder-multiple-outline', active: 'mdi-folder-multiple', to: { name: 'documents' } }
const tasks = { title: t.navTasks, icon: 'mdi-checkbox-marked-circle-outline', active: 'mdi-checkbox-marked-circle', to: { name: 'tasks' } }
const payments = { title: t.navPayments, icon: 'mdi-wallet-outline', active: 'mdi-wallet', to: { name: 'payments' } }
const assets = { title: t.navAssets, icon: 'mdi-television-classic', active: 'mdi-television-classic', to: { name: 'assets' } }
const calendar = { title: t.navCalendar, icon: 'mdi-calendar-month-outline', active: 'mdi-calendar-month', to: { name: 'calendar' } }
const members = { title: t.navMembers, icon: 'mdi-account-group-outline', active: 'mdi-account-group', to: { name: 'members' } }
const account = { title: t.account, icon: 'mdi-account-circle-outline', active: 'mdi-account-circle', to: { name: 'account' } }

// The full name goes in the title attribute; the bar only truncates it visually.
const householdName = computed(() => session.me?.household.name ?? '')

const choice = ref<Choice>(loadChoice())

function applyChoice(c: Choice) {
  choice.value = c
  theme.global.name.value = themeName(c)
  saveChoice(c)
}

function toggleTheme() {
  applyChoice({ ...choice.value, mode: choice.value.mode === 'dark' ? 'light' : 'dark' })
}

function pickPalette(palette: PaletteId) {
  applyChoice({ ...choice.value, palette })
}

async function logout() {
  try {
    await session.logout()
  } catch {
    // local state is cleared by the store; the login page is the sane place to land
  } finally {
    await router.push({ name: 'login' })
  }
}
</script>

<template>
  <v-app-bar color="background" flat class="shell-bar">
    <div class="bar-inner">
      <BrandLogo :icon="!mdAndUp" :height="28" class="brand" />
      <nav v-if="mdAndUp" :aria-label="t.navMain" class="top-nav">
        <router-link v-slot="{ href, navigate, isExactActive }" :to="home.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isExactActive }"
            :aria-current="isExactActive ? 'page' : undefined"
            @click="navigate"
          >{{ home.title }}</a>
        </router-link>
        <v-menu v-model="foodMenuOpen" location="bottom">
          <template #activator="{ props }">
            <button
              v-bind="props"
              type="button"
              class="nav-link food-toggle"
              :class="{ on: inFood }"
              aria-haspopup="menu"
              :aria-expanded="foodMenuOpen"
            >
              {{ t.navFood }}
              <v-icon icon="mdi-chevron-down" size="18" />
            </button>
          </template>
          <v-list min-width="230" :aria-label="t.navFood" class="pa-2">
            <v-list-item v-for="i in foodItems" :key="i.title" :prepend-icon="i.icon" :title="i.title" :to="i.to" />
          </v-list>
        </v-menu>
        <router-link v-slot="{ href, navigate }" :to="documents.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: inDocuments }"
            :aria-current="route.name === 'documents' ? 'page' : undefined"
            @click="navigate"
          >{{ documents.title }}</a>
        </router-link>
        <router-link v-slot="{ href, navigate, isActive }" :to="tasks.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isActive }"
            :aria-current="isActive ? 'page' : undefined"
            @click="navigate"
          >{{ tasks.title }}</a>
        </router-link>
        <router-link v-slot="{ href, navigate, isActive }" :to="payments.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isActive }"
            :aria-current="isActive ? 'page' : undefined"
            @click="navigate"
          >{{ payments.title }}</a>
        </router-link>
        <router-link v-slot="{ href, navigate, isActive }" :to="assets.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isActive }"
            :aria-current="isActive ? 'page' : undefined"
            @click="navigate"
          >{{ assets.title }}</a>
        </router-link>
        <router-link v-slot="{ href, navigate, isActive }" :to="calendar.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isActive }"
            :aria-current="isActive ? 'page' : undefined"
            @click="navigate"
          >{{ calendar.title }}</a>
        </router-link>
        <router-link v-slot="{ href, navigate, isActive }" :to="members.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isActive }"
            :aria-current="isActive ? 'page' : undefined"
            @click="navigate"
          >{{ members.title }}</a>
        </router-link>
        <router-link v-slot="{ href, navigate, isActive }" :to="account.to" custom>
          <a
            :href="href"
            class="nav-link"
            :class="{ on: isActive }"
            :aria-current="isActive ? 'page' : undefined"
            @click="navigate"
          >{{ account.title }}</a>
        </router-link>
      </nav>
      <v-spacer />
      <span v-if="lgAndUp" class="household-name text-body-2 text-medium-emphasis mr-3" :title="householdName">{{ householdName }}</span>
      <v-menu v-model="menuOpen" :close-on-content-click="false">
        <template #activator="{ props }">
          <v-btn v-bind="props" icon variant="text" :title="t.account" :aria-label="t.account">
            <span class="avatar-btn">{{ initial(session.me?.user.displayName ?? '') }}</span>
          </v-btn>
        </template>
        <v-list min-width="240" class="pa-2">
          <v-list-subheader v-if="!lgAndUp" class="household-name" :title="householdName">{{ householdName }}</v-list-subheader>
          <template v-if="!mdAndUp">
            <!-- Kalendarz to powierzchnia przeglądowa, nie codzienna akcja: na telefonie wchodzi
                 do menu awatara (2 tapnięcia), żeby nie powiększać dolnych zakładek. -->
            <v-list-item :prepend-icon="assets.icon" :title="assets.title" :to="assets.to" />
            <v-list-item :prepend-icon="calendar.icon" :title="calendar.title" :to="calendar.to" />
            <v-list-item :prepend-icon="members.icon" :title="members.title" :to="members.to" />
            <v-list-item :prepend-icon="account.icon" :title="account.title" :to="account.to" />
            <v-divider class="my-2" />
          </template>
          <v-list-subheader>{{ t.palette }}</v-list-subheader>
          <v-list-item
            v-for="p in PALETTES"
            :key="p.id"
            :active="p.id === choice.palette"
            :title="t.paletteNames[p.id]"
            @click="pickPalette(p.id)"
          >
            <template #append>
              <span class="d-flex ga-1">
                <span v-for="c in p.swatch" :key="c" class="swatch" :style="{ backgroundColor: c }" />
              </span>
            </template>
          </v-list-item>
          <v-divider class="my-2" />
          <v-list-item prepend-icon="mdi-theme-light-dark" :title="t.theme" @click="toggleTheme" />
          <v-list-item prepend-icon="mdi-home-edit-outline" :title="t.householdSettings" :to="{ name: 'household' }" />
          <v-list-item prepend-icon="mdi-logout" :title="t.signOut" @click="logout" />
        </v-list>
      </v-menu>
    </div>
  </v-app-bar>

  <v-main class="shell-main">
    <v-container class="py-4 content">
      <router-view v-slot="{ Component }">
        <transition name="page" mode="out-in"><component :is="Component" /></transition>
      </router-view>
    </v-container>
  </v-main>

  <v-bottom-navigation v-if="!mdAndUp" tag="nav" :aria-label="t.navMain" grow class="bottom-nav" height="72">
    <router-link v-slot="{ href, navigate, isExactActive }" :to="home.to" custom>
      <a
        :href="href"
        class="nav-item"
        :class="{ on: isExactActive }"
        :aria-current="isExactActive ? 'page' : undefined"
        @click="navigate"
      >
        <v-icon :icon="isExactActive ? home.active : home.icon" />
        {{ home.title }}
      </a>
    </router-link>
    <v-menu v-model="foodMenuOpen" location="top">
      <template #activator="{ props }">
        <button
          v-bind="props"
          type="button"
          class="nav-item"
          :class="{ on: inFood }"
          aria-haspopup="menu"
          :aria-expanded="foodMenuOpen"
        >
          <v-icon icon="mdi-silverware-fork-knife" />
          {{ t.navFood }}
        </button>
      </template>
      <v-list min-width="230" :aria-label="t.navFood" class="pa-2">
        <v-list-item v-for="i in foodItems" :key="i.title" :prepend-icon="i.icon" :title="i.title" :to="i.to" />
      </v-list>
    </v-menu>
    <router-link v-slot="{ href, navigate }" :to="documents.to" custom>
      <a
        :href="href"
        class="nav-item"
        :class="{ on: inDocuments }"
        :aria-current="route.name === 'documents' ? 'page' : undefined"
        @click="navigate"
      >
        <v-icon :icon="inDocuments ? documents.active : documents.icon" />
        {{ documents.title }}
      </a>
    </router-link>
    <router-link v-slot="{ href, navigate, isActive }" :to="tasks.to" custom>
      <a
        :href="href"
        class="nav-item"
        :class="{ on: isActive }"
        :aria-current="isActive ? 'page' : undefined"
        @click="navigate"
      >
        <v-icon :icon="isActive ? tasks.active : tasks.icon" />
        {{ tasks.title }}
      </a>
    </router-link>
    <router-link v-slot="{ href, navigate, isActive }" :to="payments.to" custom>
      <a
        :href="href"
        class="nav-item"
        :class="{ on: isActive }"
        :aria-current="isActive ? 'page' : undefined"
        @click="navigate"
      >
        <v-icon :icon="isActive ? payments.active : payments.icon" />
        {{ payments.title }}
      </a>
    </router-link>
  </v-bottom-navigation>

  <v-snackbar
    :key="notice.seq"
    v-model="notice.open"
    :timeout="4000"
    color="secondary"
    :location="mdAndUp ? 'bottom' : 'top'"
    :class="{ 'notice-phone': !mdAndUp }"
    role="status"
  >
    <span class="d-inline-flex align-center ga-2"><v-icon icon="mdi-check-circle" size="small" />{{ notice.text }}</span>
    <template #actions>
      <v-btn variant="text" :aria-label="t.close" icon="mdi-close" size="small" @click="notice.open = false" />
    </template>
  </v-snackbar>
</template>

<style scoped>
.swatch { width: 14px; height: 14px; border-radius: 50%; border: 1px solid rgba(128, 128, 128, 0.45); }
.avatar-btn {
  width: 36px; height: 36px; border-radius: 50%; display: grid; place-items: center; font-weight: 700;
  background: rgb(var(--v-theme-primary)); color: rgb(var(--v-theme-on-primary));
}
.shell-bar { border-bottom: 1px solid var(--mp-line); }
.bar-inner {
  display: flex; align-items: center; gap: 24px; width: 100%; max-width: var(--mp-content-max); margin: 0 auto;
  /* iPhone w poziomie: nie wchodzimy pod wycięcie ekranu (viewport-fit=cover w index.html) */
  padding: 0 max(16px, env(safe-area-inset-right)) 0 max(16px, env(safe-area-inset-left));
}
.brand { flex: none; }
.top-nav { display: flex; align-items: center; gap: 4px; }
.nav-link {
  padding: 8px 14px; border-radius: var(--mp-radius-control); font-size: 16px; font-weight: 500;
  text-decoration: none; color: rgb(var(--v-theme-on-surface));
}
/* Sekcja z menu (Jedzenie) to przycisk, nie link — zerujemy domyślny wygląd przycisku. */
button.nav-link { background: none; border: 0; font: inherit; cursor: pointer; display: inline-flex; align-items: center; gap: 2px; }
.nav-link:hover { background: rgba(var(--v-theme-on-surface), 0.06); }
.nav-link.on { background: rgb(var(--v-theme-surface-variant)); font-weight: 700; }
.household-name { max-width: 200px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.content {
  max-width: var(--mp-content-max); margin-inline: auto;
  padding-left: max(16px, env(safe-area-inset-left)); padding-right: max(16px, env(safe-area-inset-right));
}
/* Pasek home iPhone'a: dolna nawigacja rośnie o strefę bezpieczną, a treść odsuwa się o tyle samo. */
.shell-main { padding-bottom: calc(var(--v-layout-bottom) + env(safe-area-inset-bottom)); }
.bottom-nav {
  background: rgb(var(--v-theme-surface)) !important; border-top: 1px solid var(--mp-line);
  /* Vuetify ustawia wysokość inline (72px); dokładamy pasek home pod zakładkami. */
  height: calc(72px + env(safe-area-inset-bottom)) !important;
  padding-bottom: env(safe-area-inset-bottom);
}
.nav-item {
  display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 4px; flex: 1; min-width: 0;
  margin: 8px 2px; border-radius: var(--mp-radius-control); font-size: 11px; font-weight: 500;
  text-decoration: none; color: rgba(var(--v-theme-on-surface), 0.7);
}
button.nav-item { background: none; border: 0; font: inherit; cursor: pointer; }
.nav-item.on { background: rgb(var(--v-theme-surface-variant)); color: rgb(var(--v-theme-on-surface)); font-weight: 700; }
.page-enter-active, .page-leave-active { transition: opacity 0.15s ease, transform 0.15s ease; }
.page-enter-from { opacity: 0; transform: translateY(6px); }
.page-leave-to { opacity: 0; }
@media (prefers-reduced-motion: reduce) { .page-enter-active, .page-leave-active { transition: none; } }
</style>

<style>
/* On phones the notice sits below the app bar, clear of the bottom navigation and quick add. */
.notice-phone .v-snackbar__wrapper { margin-top: 72px; }
</style>
