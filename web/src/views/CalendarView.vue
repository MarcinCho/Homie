<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { intl } from '../i18n'
import { CAL_KINDS, CAL_KIND_COLOR, gridDates, gridWeeks, monthBounds, monthTitle, shiftMonth, type CalKind, type CalendarDay } from '../calendar'
import { warrantyChip } from '../assets'
import { entryTitle } from '../mealprep'
import { errorText, t } from '../messages'
import { currentMonth, formatPln } from '../payments'
import { shortDate } from '../polish'
import { validityOf } from '../documents'
import { isTaskOverdue } from '../tasks'
import { avatarColor } from '../today'
import { formatDay, isoDate } from '../weeks'
import type { Asset, Document, Payment, PlanEntry, Slot, Task } from '../api/types'
import CookBadge from '../components/notebook/CookBadge.vue'
import NoteCard from '../components/notebook/NoteCard.vue'
import NoteRow from '../components/notebook/NoteRow.vue'
import EmptyState from '../components/EmptyState.vue'
import { useAssets } from '../stores/assets'
import { useDocuments } from '../stores/documents'
import { useMembers } from '../stores/members'
import { usePayments } from '../stores/payments'
import { usePlan } from '../stores/plan'
import { useRecipes } from '../stores/recipes'
import { useTasks } from '../stores/tasks'

// One common view of everything with a date: meals from the weekly plan, task deadlines,
// payment due dates, document validity and equipment warranty ends. Five parallel loads,
// client-side date filtering.
const now = new Date()
const todayDate = isoDate(now)

const plan = usePlan()
const tasks = useTasks()
const payments = usePayments()
const documents = useDocuments()
const assets = useAssets()
const members = useMembers()
const recipes = useRecipes()

const month = ref(currentMonth(now))
const selected = ref('')
const planEntries = ref<PlanEntry[]>([])
const loading = ref(false)
const loaded = ref(false)
const error = ref('')

const dates = computed(() => gridDates(month.value))
const bounds = computed(() => monthBounds(month.value))
const title = computed(() => monthTitle(month.value))

// The plan loads one week at a time through the existing store; the weeks of the visible month
// (5-6) load one after another and merge into a local list.
async function loadPlanWeeks() {
  const acc: PlanEntry[] = []
  for (const week of gridWeeks(month.value)) {
    await plan.load(week)
    acc.push(...plan.entries)
  }
  planEntries.value = acc
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    await Promise.all([
      loadPlanWeeks(),
      tasks.load({ status: 'all' }),
      payments.load({ status: 'all' }),
      documents.load(),
      assets.load(),
      members.load().catch(() => {}),
      recipes.load().catch(() => {}),
    ])
    loaded.value = true
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}

watch(month, () => void load())
onMounted(() => void load())

const recipeTitles = computed(() => Object.fromEntries(recipes.items.map((r) => [r.id, r.title])))

// Map date -> everything that happens on it.
const dayMap = computed(() => {
  const map = new Map<string, CalendarDay>()
  const day = (date: string): CalendarDay => {
    let d = map.get(date)
    if (!d) {
      d = { date, meal: [], task: [], payment: [], document: [], asset: [] }
      map.set(date, d)
    }
    return d
  }
  for (const date of dates.value) day(date)
  for (const e of planEntries.value) day(e.date).meal.push(e)
  for (const x of tasks.items) if (x.dueDate) day(x.dueDate).task.push(x)
  for (const p of payments.items) if (p.dueDate) day(p.dueDate).payment.push(p)
  for (const d of documents.items) if (d.validUntil) day(d.validUntil).document.push(d)
  for (const a of assets.items) if (a.warrantyUntil) day(a.warrantyUntil).asset.push(a)
  return map
})

const dayOf = (date: string): CalendarDay =>
  dayMap.value.get(date) ?? { date, meal: [], task: [], payment: [], document: [], asset: [] }

// Kinds present on the day, in a stable order; an empty day gets no marks at all.
const marksOf = (d: CalendarDay) =>
  CAL_KINDS.filter((k) => d[k].length > 0).map((kind) => ({ kind, count: d[kind].length, label: kindLabel(kind, d[kind].length) }))

function kindLabel(kind: CalKind, n: number): string {
  return kind === 'meal' ? t.calCountMeal(n) : kind === 'task' ? t.calCountTask(n) : kind === 'payment' ? t.calCountPayment(n) : kind === 'asset' ? t.calCountAsset(n) : t.calCountDocument(n)
}

const dayLabel = (d: CalendarDay) => {
  const counts = marksOf(d).map((m) => m.label)
  return `${formatDay(d.date)}${counts.length ? ' — ' + counts.join(', ') : ''}`
}

function shift(n: number) {
  selected.value = ''
  month.value = shiftMonth(month.value, n)
}

function goToday() {
  selected.value = todayDate
  if (month.value !== currentMonth(now)) month.value = currentMonth(now)
}

function pick(date: string) {
  selected.value = selected.value === date ? '' : date
}

// Selected day for the panel below the grid.
const day = computed(() => (selected.value ? dayOf(selected.value) : null))

const slotTitle = (slot: Slot) => t.slotNames[slot]
const mealTitle = (e: PlanEntry) => entryTitle(e, e.recipeId ? (recipeTitles.value[e.recipeId] ?? '…') : null)
const cookOf = (e: PlanEntry) => (e.cookUserId ? members.name(e.cookUserId) : '')
const colorOf = (id: string) => avatarColor(id, members.ids)
const isOutside = (date: string) => date < bounds.value.first || date > bounds.value.last

// Tasks: status carries the colour — done green, open default, overdue red.
const taskClass = (x: Task) => (x.status === 'done' ? 'row-done' : isTaskOverdue(x, now) ? 'row-overdue' : '')

// Payments: income shows green with a plus.
const paymentAmount = (p: Payment) => (p.direction === 'in' ? `+${formatPln(p.amountCents)}` : formatPln(p.amountCents))
const paymentClass = (p: Payment) => (p.direction === 'in' ? 'text-success' : '')

// Documents: the same validity wording and colours as the dashboard.
const docValidity = (d: Document) => {
  if (!d.validUntil) return { text: '', color: undefined as string | undefined }
  const v = validityOf(d, now)
  const prefix = v === 'expired' ? t.documentExpired : t.documentValidToShort
  return { text: `${prefix} ${shortDate(d.validUntil, now)}`, color: v === 'expired' ? 'error' : v === 'soon' ? 'warning' : undefined }
}

// Equipment warranties: the same chip wording and colours as the inventory view.
const assetWarranty = (a: Asset) => warrantyChip(a, now)

const dayTitle = computed(() => {
  if (!selected.value) return ''
  const s = new Date(selected.value + 'T00:00').toLocaleDateString(intl, { weekday: 'long', day: 'numeric', month: 'long' })
  return s.charAt(0).toUpperCase() + s.slice(1)
})

const dayEmpty = computed(() => {
  if (!day.value) return false
  return CAL_KINDS.every((k) => day.value![k].length === 0)
})

const hasData = computed(() => {
  for (const date of dates.value) if (CAL_KINDS.some((k) => dayOf(date)[k].length > 0)) return true
  return false
})
</script>

<template>
  <div class="d-flex align-center flex-wrap ga-2 mb-2">
    <h1 class="text-h5 mr-auto">{{ t.calendar }}</h1>
    <div class="cal-nav d-flex align-center ga-1">
      <v-btn icon="mdi-chevron-left" variant="text" :aria-label="t.calPrev" data-test="cal-prev" @click="shift(-1)" />
      <v-btn variant="text" data-test="cal-today" @click="goToday">{{ t.today }}</v-btn>
      <v-btn icon="mdi-chevron-right" variant="text" :aria-label="t.calNext" data-test="cal-next" @click="shift(1)" />
    </div>
  </div>

  <div class="text-subtitle-1 mp-display mb-3" data-test="cal-title" aria-live="polite">{{ title }}</div>

  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">
    {{ error }}
    <template #append><v-btn variant="text" @click="load">{{ t.retry }}</v-btn></template>
  </v-alert>
  <v-progress-linear v-if="loading && !loaded" indeterminate class="mb-4" :aria-label="t.loading" />

  <EmptyState v-if="loaded && !hasData && !error" :title="t.calEmpty" :hint="t.calEmptyHint" />

  <div v-else-if="!error" class="cal-grid" data-test="cal-grid">
    <div v-for="d in t.dayNames" :key="d" class="cal-weekday" aria-hidden="true">{{ d }}</div>
    <button
      v-for="date in dates"
      :key="date"
      type="button"
      class="cal-day"
      :class="{ outside: isOutside(date), today: date === todayDate, on: date === selected }"
      :data-date="date"
      :aria-label="dayLabel(dayOf(date))"
      :aria-pressed="date === selected"
      @click="pick(date)"
    >
      <span class="cal-num mp-num">{{ Number(date.slice(8)) }}</span>
      <span v-if="marksOf(dayOf(date)).length" class="cal-marks">
        <span
          v-for="m in marksOf(dayOf(date))"
          :key="m.kind"
          class="cal-mark"
          :class="'cal-mark--' + m.kind"
          :title="m.label"
        >
          <i class="dot" :class="'bg-' + CAL_KIND_COLOR[m.kind]" aria-hidden="true" />{{ m.count }}
        </span>
      </span>
    </button>
  </div>

  <NoteCard v-if="day" class="mt-4 day-panel" :title="dayTitle">
    <div v-if="dayEmpty" class="text-body-2 text-medium-emphasis" data-test="day-empty">{{ t.calNothingOn }}</div>
    <div v-else class="day-rows">
      <NoteRow v-for="e in day.meal" :key="e.id" :label="slotTitle(e.slot)">
        <span class="row-title">{{ mealTitle(e) }}</span>
        <span v-if="cookOf(e)" class="row-meta">{{ t.cooks }} <CookBadge :name="cookOf(e)" :color="colorOf(e.cookUserId!)" /></span>
      </NoteRow>
      <NoteRow v-for="x in day.task" :key="x.id" :label="t.taskStatuses[x.status]">
        <span class="row-title" :class="taskClass(x)">{{ x.title }}</span>
        <span class="row-meta">
          <v-chip v-if="isTaskOverdue(x, now)" size="x-small" color="error" variant="flat">{{ t.taskOverdue }}</v-chip>
        </span>
      </NoteRow>
      <NoteRow v-for="p in day.payment" :key="p.id" :label="t.paymentStatuses[p.status]">
        <span class="row-title">{{ p.title }}</span>
        <span class="row-meta"><b class="mp-num" :class="paymentClass(p)">{{ paymentAmount(p) }}</b></span>
      </NoteRow>
      <NoteRow v-for="d in day.document" :key="d.id" :label="t.documentCategories[d.category] ?? d.category">
        <span class="row-title">{{ d.title }}</span>
        <span class="row-meta">
          <v-chip v-if="docValidity(d).text" size="x-small" :color="docValidity(d).color" :variant="docValidity(d).color ? 'flat' : 'text'" class="mp-num">
            {{ docValidity(d).text }}
          </v-chip>
        </span>
      </NoteRow>
      <NoteRow v-for="a in day.asset" :key="a.id" :label="t.assetWarranty">
        <span class="row-title">{{ a.name }}</span>
        <span class="row-meta">
          <v-chip v-if="assetWarranty(a).text" size="x-small" :color="assetWarranty(a).color" :variant="assetWarranty(a).color ? 'flat' : 'text'" class="mp-num">
            {{ assetWarranty(a).text }}
          </v-chip>
        </span>
      </NoteRow>
    </div>
  </NoteCard>
</template>

<style scoped>
.cal-nav { min-height: 40px; }
.cal-grid {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 4px;
}
.cal-weekday { text-align: center; font-size: 12px; font-weight: 600; color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity)); padding-bottom: 2px; }
.cal-day {
  min-height: 60px; display: flex; flex-direction: column; align-items: flex-start; gap: 3px;
  padding: 4px 6px; border: 1px solid var(--mp-line); border-radius: var(--mp-radius-control);
  background: rgb(var(--v-theme-surface)); font: inherit; color: inherit; cursor: pointer; text-align: start;
}
.cal-day:hover { background: rgb(var(--v-theme-surface-variant)); }
.cal-day.outside { opacity: 0.45; }
.cal-day.today { border-color: rgb(var(--v-theme-primary)); border-width: 2px; padding: 3px 5px; }
.cal-day.on { background: rgb(var(--v-theme-surface-variant)); border-color: rgb(var(--v-theme-primary)); }
.cal-num { font-size: 0.8125rem; font-weight: 600; }
.cal-marks { display: flex; flex-wrap: wrap; gap: 2px; }
.cal-mark {
  display: inline-flex; align-items: center; gap: 3px; padding: 0 5px; border-radius: 999px;
  background: rgb(var(--v-theme-surface-variant)); font-size: 0.6875rem; line-height: 1.6; font-variant-numeric: tabular-nums;
}
.cal-mark .dot { width: 7px; height: 7px; border-radius: 50%; }
.day-panel .row-title { display: block; font-family: var(--v-font-display); font-weight: 600; overflow-wrap: anywhere; }
.row-done { color: rgb(var(--v-theme-success)); text-decoration: line-through; }
.row-overdue { color: rgb(var(--v-theme-error)); font-weight: 700; }
.row-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; margin-top: 2px; font-size: 0.8125rem; }
@media (max-width: 599px) {
  .cal-day { min-height: 48px; padding: 3px 4px; gap: 2px; }
  .cal-num { font-size: 0.75rem; }
  .cal-mark { padding: 0 4px; font-size: 0.625rem; }
}
</style>
