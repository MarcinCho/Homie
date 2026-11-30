<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { accountErrorText, errorText, t } from '../messages'
import LanguageSwitch from '../components/LanguageSwitch.vue'
import ReminderSettings from '../components/ReminderSettings.vue'
import { useNutrition } from '../stores/nutrition'
import { useSession } from '../stores/session'
import type { Macros } from '../api/types'

const nutrition = useNutrition()
const session = useSession()
const router = useRouter()
const enabled = ref(false)
const goal = ref<Macros>({ kcal: null, protein: null, carbs: null, fat: null })
const portionOn = ref(false)
const portionFactor = ref<number | ''>('')
const error = ref('')
const saved = ref(false)
const busy = ref(false)

// Zmiana hasła.
const pw = reactive({ current: '', next: '' })
const pwError = ref('')
const pwSaved = ref(false)
const pwBusy = ref(false)

// Usuwanie konta: potwierdzenie dwuetapowe (jak usuwanie przepisów) plus hasło.
const confirming = ref(false)
const deletePassword = ref('')
const deleteError = ref('')
const deleteBusy = ref(false)

const fields: { key: keyof Macros; label: string; max: number }[] = [
  { key: 'kcal', label: t.goalKcal, max: 20000 },
  { key: 'protein', label: t.goalProtein, max: 2000 },
  { key: 'carbs', label: t.goalCarbs, max: 2000 },
  { key: 'fat', label: t.goalFat, max: 2000 },
]

function fill() {
  if (!nutrition.settings) return
  enabled.value = nutrition.settings.enabled
  goal.value = { ...nutrition.settings.goal }
  portionOn.value = nutrition.settings.portionFactor !== null && nutrition.settings.portionFactor !== undefined
  portionFactor.value = portionOn.value ? (nutrition.settings.portionFactor as number) : ''
}

async function save() {
  error.value = ''
  saved.value = false
  busy.value = true
  try {
    const factor = portionOn.value && typeof portionFactor.value === 'number' && Number.isFinite(portionFactor.value)
      ? portionFactor.value
      : null
    await nutrition.saveSettings({ enabled: enabled.value, goal: goal.value, portionFactor: factor })
    fill()
    saved.value = true
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  try {
    await nutrition.loadSettings()
    fill()
  } catch (e) {
    error.value = errorText(e)
  }
})

async function changePassword() {
  pwError.value = ''
  pwSaved.value = false
  if (pw.next.length < 12) {
    pwError.value = t.passwordTooShort
    return
  }
  pwBusy.value = true
  try {
    await session.changePassword(pw.current, pw.next)
    pw.current = ''
    pw.next = ''
    pwSaved.value = true
  } catch (e) {
    pwError.value = accountErrorText(e)
  } finally {
    pwBusy.value = false
  }
}

async function deleteAccount() {
  deleteError.value = ''
  deleteBusy.value = true
  try {
    await session.deleteAccount(deletePassword.value) // server kills every session
    await router.push({ name: 'login', query: { notice: 'deleted' } })
  } catch (e) {
    deleteError.value = accountErrorText(e)
  } finally {
    deleteBusy.value = false
  }
}
</script>

<template>
  <h1 class="text-h5 mb-4">{{ t.accountTitle }}</h1>
  <LanguageSwitch class="mb-4" />
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
  <v-alert v-if="saved" type="success" variant="tonal" class="mb-4">{{ t.saved }}</v-alert>
  <v-card variant="outlined" class="pa-4" style="max-width: 560px">
    <v-switch v-model="enabled" :label="t.trackNutrition" :hint="t.trackNutritionHint" persistent-hint color="primary" />
    <template v-if="enabled">
      <v-switch
        v-model="portionOn"
        data-test="portion-switch"
        :label="t.portionScaling"
        :hint="t.portionScalingHint"
        persistent-hint
        color="primary"
        class="mt-4"
      />
      <v-text-field
        v-if="portionOn"
        v-model.number="portionFactor"
        data-test="portion-factor"
        :label="t.portionFactorLabel"
        type="number"
        min="0.25"
        max="5"
        step="0.25"
        inputmode="decimal"
        :hint="t.portionFactorHint"
        persistent-hint
        class="mt-2"
      />
      <h2 class="text-subtitle-1 mt-6">{{ t.dailyGoal }}</h2>
      <p class="text-body-2 text-medium-emphasis mb-3">{{ t.dailyGoalHint }}</p>
      <v-row dense>
        <v-col v-for="f in fields" :key="f.key" cols="12" sm="6">
          <v-text-field v-model.number="goal[f.key]" :label="f.label" type="number" min="0" :max="f.max" inputmode="decimal" />
        </v-col>
      </v-row>
    </template>
    <div class="mt-4">
      <v-btn color="primary" :loading="busy" @click="save">{{ t.save }}</v-btn>
    </div>
  </v-card>

  <v-card variant="outlined" class="pa-4 mt-2" style="max-width: 560px">
    <h2 class="text-subtitle-1 mb-2">{{ t.changePasswordTitle }}</h2>
    <v-alert v-if="pwError" type="error" variant="tonal" class="mb-4">{{ pwError }}</v-alert>
    <v-alert v-if="pwSaved" type="success" variant="tonal" class="mb-4">{{ t.saved }}</v-alert>
    <v-text-field v-model="pw.current" :label="t.currentPassword" type="password" autocomplete="current-password" />
    <v-text-field v-model="pw.next" :label="t.newPassword" :hint="t.passwordHint" persistent-hint type="password" autocomplete="new-password" class="mb-4" />
    <v-btn color="primary" :loading="pwBusy" @click="changePassword">{{ t.changePasswordTitle }}</v-btn>
  </v-card>

  <v-card variant="outlined" class="pa-4 mt-2" style="max-width: 560px">
    <h2 class="text-subtitle-1 mb-2">{{ t.deleteAccountTitle }}</h2>
    <p class="text-body-2 text-medium-emphasis mb-3">{{ t.deleteAccountHint }}</p>
    <v-alert v-if="deleteError" type="error" variant="tonal" class="mb-4">{{ deleteError }}</v-alert>
    <v-btn v-if="!confirming" color="error" variant="text" @click="confirming = true">{{ t.deleteAccountTitle }}</v-btn>
    <template v-else>
      <v-alert type="warning" variant="tonal" class="mb-4">{{ t.deleteAccountConfirm }}</v-alert>
      <v-text-field v-model="deletePassword" :label="t.deleteAccountPassword" type="password" autocomplete="current-password" class="mb-2" />
      <div class="d-flex ga-2">
        <v-btn color="error" variant="text" :disabled="deleteBusy" @click="confirming = false">{{ t.cancel }}</v-btn>
        <v-btn color="error" :loading="deleteBusy" @click="deleteAccount">{{ t.deleteAccountSubmit }}</v-btn>
      </div>
    </template>
  </v-card>

  <ReminderSettings class="mt-2" />
</template>
