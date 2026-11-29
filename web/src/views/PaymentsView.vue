<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { Payment, PaymentCategory, PaymentDirection, PaymentStatus } from '../api/types'
import EmptyState from '../components/EmptyState.vue'
import PaymentDialog from '../components/PaymentDialog.vue'
import NoteCard from '../components/notebook/NoteCard.vue'
import NoteRow from '../components/notebook/NoteRow.vue'
import { paymentErrorText, t } from '../messages'
import {
  PAYMENT_CATEGORIES,
  PAYMENT_DIRECTIONS,
  currentMonth,
  daysFromNowIso,
  formatPln,
  isPaymentOverdue,
  paymentRecurrenceLabel,
} from '../payments'
import { shortDate } from '../polish'
import { useNotice } from '../stores/notice'
import { usePayments, type PaymentInput } from '../stores/payments'

const payments = usePayments()
const notice = useNotice()

const error = ref('')
const status = ref<PaymentStatus | 'all'>('pending')
const direction = ref<PaymentDirection | '' | null>('')
const category = ref<PaymentCategory | '' | null>('')
const upcoming = ref(false)
const overdue = ref(false)
const month = ref(currentMonth())

const dialogOpen = ref(false)
const editing = ref<Payment | null>(null)
const busyId = ref<string | null>(null)

let loadSeq = 0
async function load() {
  const seq = ++loadSeq
  try {
    await payments.load({
      status: status.value,
      direction: (direction.value ?? '') as PaymentDirection | '',
      category: (category.value ?? '') as PaymentCategory | '',
      dueBefore: upcoming.value ? daysFromNowIso(7) : undefined,
      overdue: overdue.value,
    })
    if (seq === loadSeq) error.value = ''
  } catch (e) {
    if (seq === loadSeq) error.value = paymentErrorText(e)
  }
}

async function loadSummary() {
  try {
    await payments.loadSummary(month.value)
  } catch (e) {
    error.value = paymentErrorText(e)
  }
}

watch([status, direction, category, upcoming, overdue], () => void load())
watch(month, () => void loadSummary())

onMounted(() => {
  void load()
  void loadSummary()
})

const filtered = computed(
  () =>
    status.value !== 'pending' ||
    Boolean(direction.value) ||
    Boolean(category.value) ||
    upcoming.value ||
    overdue.value,
)

const statusOptions: (PaymentStatus | 'all')[] = ['pending', 'paid', 'skipped', 'all']

const summaryBalance = computed(() =>
  payments.summary ? payments.summary.inCents - payments.summary.outCents : 0,
)

const categoryBreakdown = computed(() => {
  if (!payments.summary) return []
  const entries = Object.entries(payments.summary.byCategory).filter(([, v]) => v > 0)
  const max = Math.max(1, ...entries.map(([, v]) => v))
  return entries
    .sort((a, b) => b[1] - a[1])
    .map(([cat, cents]) => ({
      cat,
      label: t.paymentCategories[cat] ?? cat,
      cents,
      pct: Math.round((cents / max) * 100),
    }))
})

function openNew() {
  editing.value = null
  dialogOpen.value = true
}

function openEdit(p: Payment) {
  editing.value = p
  dialogOpen.value = true
}

async function savePayment(input: PaymentInput) {
  error.value = ''
  try {
    if (editing.value) {
      const saved = await payments.update(editing.value.id, input)
      notice.show(t.paymentSaved(saved.title))
    } else {
      const saved = await payments.create(input)
      notice.show(t.paymentSaved(saved.title))
    }
    dialogOpen.value = false
    await Promise.all([load(), loadSummary()])
  } catch (e) {
    error.value = paymentErrorText(e)
  }
}

async function removePayment() {
  if (!editing.value) return
  error.value = ''
  try {
    const title = editing.value.title
    await payments.remove(editing.value.id)
    dialogOpen.value = false
    notice.show(t.paymentDeleted(title))
    await loadSummary()
  } catch (e) {
    error.value = paymentErrorText(e)
  }
}

async function markPaid(p: Payment) {
  if (busyId.value) return
  busyId.value = p.id
  error.value = ''
  try {
    const updated = await payments.markPaid(p.id)
    if (updated.next) {
      const due = updated.next.dueDate ? shortDate(updated.next.dueDate) : ''
      notice.show(t.paymentNextCreated(formatPln(updated.next.amountCents), due))
    } else {
      notice.show(t.paymentMarkedPaid(p.title))
    }
    await Promise.all([load(), loadSummary()])
  } catch (e) {
    error.value = paymentErrorText(e)
  } finally {
    busyId.value = null
  }
}

async function markSkipped(p: Payment) {
  if (busyId.value) return
  busyId.value = p.id
  error.value = ''
  try {
    await payments.markSkipped(p.id)
    await load()
  } catch (e) {
    error.value = paymentErrorText(e)
  } finally {
    busyId.value = null
  }
}

function signedAmount(p: Payment): string {
  const formatted = formatPln(p.amountCents)
  return p.direction === 'in' ? `+${formatted}` : `−${formatted}`
}
</script>

<template>
  <div class="d-flex align-center flex-wrap ga-2 mb-4">
    <h1 class="text-h5 mr-auto">{{ t.payments }}</h1>
    <v-btn color="primary" prepend-icon="mdi-plus" @click="openNew">{{ t.newPayment }}</v-btn>
  </div>
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>

  <NoteCard class="mb-4 summary-card" :title="t.paymentSummaryTitle">
    <template #action>
      <v-text-field
        v-model="month"
        type="month"
        :aria-label="t.paymentSummaryMonth"
        density="compact"
        hide-details
        variant="outlined"
        class="month-picker"
      />
    </template>
    <div v-if="payments.summary" class="summary-grid">
      <div class="summary-stat">
        <div class="text-caption text-medium-emphasis">{{ t.paymentSummaryIn }}</div>
        <div class="text-h6 mp-num text-success">{{ formatPln(payments.summary.inCents) }}</div>
      </div>
      <div class="summary-stat">
        <div class="text-caption text-medium-emphasis">{{ t.paymentSummaryOut }}</div>
        <div class="text-h6 mp-num text-error">{{ formatPln(payments.summary.outCents) }}</div>
      </div>
      <div class="summary-stat">
        <div class="text-caption text-medium-emphasis">{{ t.paymentSummaryBalance }}</div>
        <div class="text-h6 mp-num" :class="summaryBalance >= 0 ? 'text-success' : 'text-error'">
          {{ formatPln(summaryBalance) }}
        </div>
      </div>
    </div>
    <div v-if="categoryBreakdown.length" class="mt-3">
      <div class="text-caption text-medium-emphasis mb-1">{{ t.paymentSummaryByCategory }}</div>
      <div v-for="row in categoryBreakdown" :key="row.cat" class="cat-bar-row">
        <div class="d-flex justify-space-between text-body-2">
          <span>{{ row.label }}</span>
          <span class="mp-num">{{ formatPln(row.cents) }}</span>
        </div>
        <v-progress-linear :model-value="row.pct" color="primary" height="6" rounded />
      </div>
    </div>
    <div v-else-if="payments.summary" class="text-body-2 text-medium-emphasis mt-2">
      {{ t.paymentSummaryEmpty }}
    </div>
  </NoteCard>

  <v-progress-linear v-if="!payments.loaded && !error" indeterminate class="mb-4" :aria-label="t.loading" />

  <div class="payment-filters">
    <v-chip-group
      v-model="status"
      mandatory
      selected-class="text-primary"
      color="primary"
      class="payment-status"
      :aria-label="t.paymentStatus"
    >
      <v-chip v-for="s in statusOptions" :key="s" :value="s" filter variant="outlined">
        {{ t.paymentStatuses[s] }}
      </v-chip>
    </v-chip-group>
    <v-select
      v-model="direction"
      :label="t.paymentDirection"
      :items="[{ title: t.paymentAllDirections, value: '' }, ...PAYMENT_DIRECTIONS.map((d) => ({ title: t.paymentDirections[d], value: d }))]"
      hide-details
      clearable
      class="payment-direction"
    />
    <v-select
      v-model="category"
      :label="t.paymentCategory"
      :items="[{ title: t.paymentAllCategories, value: '' }, ...PAYMENT_CATEGORIES.map((c) => ({ title: t.paymentCategories[c], value: c }))]"
      hide-details
      clearable
      class="payment-category"
    />
    <v-switch v-model="upcoming" :label="t.paymentUpcoming" color="primary" density="compact" hide-details />
    <v-switch v-model="overdue" :label="t.paymentOverdueOnly" color="error" density="compact" hide-details />
  </div>

  <EmptyState v-if="payments.loaded && !payments.items.length && !error && !filtered" :title="t.noPayments" :hint="t.noPaymentsHint" />
  <div v-else-if="payments.loaded && !payments.items.length && !error" class="text-body-2 text-medium-emphasis pa-4">
    {{ t.noPaymentsFound }}
  </div>
  <v-card v-else-if="payments.items.length" class="payment-list">
    <NoteRow
      v-for="p in payments.items"
      :key="p.id"
      tag="div"
      class="payment-row"
      :label="t.paymentCategories[p.category]"
    >
      <div class="payment-body" role="button" tabindex="0" @click="openEdit(p)" @keydown.enter="openEdit(p)">
        <div class="d-flex align-center flex-wrap ga-2">
          <span class="font-weight-bold">{{ p.title }}</span>
          <span
            class="mp-num font-weight-bold"
            :class="p.direction === 'in' ? 'text-success' : 'text-error'"
          >
            {{ signedAmount(p) }}
          </span>
        </div>
        <div class="d-flex flex-wrap align-center ga-2 mt-1">
          <v-chip
            v-if="p.dueDate"
            size="x-small"
            :color="isPaymentOverdue(p) ? 'error' : undefined"
            :variant="isPaymentOverdue(p) ? 'flat' : 'text'"
          >
            {{ shortDate(p.dueDate) }}<template v-if="isPaymentOverdue(p)"> · {{ t.paymentOverdue }}</template>
          </v-chip>
          <v-chip
            v-if="p.recurInterval && p.recurUnit"
            size="x-small"
            variant="tonal"
            prepend-icon="mdi-repeat"
          >
            {{ paymentRecurrenceLabel(p.recurInterval, p.recurUnit) }}
          </v-chip>
          <span v-if="p.status === 'paid' && p.paidOn" class="text-caption text-medium-emphasis">
            {{ t.paymentPaidOn }} {{ shortDate(p.paidOn) }}
          </span>
        </div>
        <div v-if="p.notes" class="text-caption text-medium-emphasis mt-1">{{ p.notes }}</div>
      </div>
      <template v-if="p.status === 'pending'" #action>
        <div class="d-flex ga-1">
          <v-btn
            size="small"
            color="primary"
            variant="tonal"
            prepend-icon="mdi-check"
            :loading="busyId === p.id"
            @click="markPaid(p)"
          >
            {{ t.paymentMarkPaid }}
          </v-btn>
          <v-btn
            size="small"
            icon="mdi-skip-next-outline"
            variant="text"
            :loading="busyId === p.id"
            :aria-label="`${t.paymentMarkSkipped}: ${p.title}`"
            @click="markSkipped(p)"
          />
        </div>
      </template>
    </NoteRow>
  </v-card>

  <PaymentDialog v-model="dialogOpen" :payment="editing" @save="savePayment" @remove="removePayment" />
</template>

<style scoped>
.month-picker { max-width: 170px; }
.summary-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.cat-bar-row { margin-top: 8px; }
.payment-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  margin-bottom: 16px;
}
.payment-direction { flex: 0 1 170px; }
.payment-category { flex: 0 1 200px; }
.payment-list { overflow: hidden; }
.payment-row:hover { background: rgb(var(--v-theme-surface-variant)); }
.payment-row:last-child { border-bottom: 0; }
.payment-body { cursor: pointer; width: 100%; }
@media (max-width: 599px) {
  .summary-grid { grid-template-columns: 1fr; }
}
</style>
