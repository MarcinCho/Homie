<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'
import { VBottomSheet, VDialog } from 'vuetify/components'
import type { Payment, PaymentCategory, PaymentDirection, PaymentRecurUnit } from '../api/types'
import { t } from '../messages'
import {
  PAYMENT_CATEGORIES,
  PAYMENT_DIRECTIONS,
  PAYMENT_RECUR_UNITS,
  centsToInput,
  parseCents,
} from '../payments'
import type { PaymentInput } from '../stores/payments'

const props = defineProps<{
  modelValue: boolean
  payment: Payment | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'save', input: PaymentInput): void
  (e: 'remove'): void
}>()

const { mdAndUp } = useDisplay()

const direction = ref<PaymentDirection>('out')
const title = ref('')
const amountText = ref('')
const category = ref<PaymentCategory>('other')
const dueDate = ref<string | null>(null)
const recurring = ref(false)
const recurInterval = ref<number>(1)
const recurUnit = ref<PaymentRecurUnit>('month')
const notes = ref('')
const confirmingDelete = ref(false)

watch(
  () => [props.modelValue, props.payment] as const,
  () => {
    if (!props.modelValue) return
    const item = props.payment
    direction.value = item?.direction ?? 'out'
    title.value = item?.title ?? ''
    amountText.value = item ? centsToInput(item.amountCents) : ''
    category.value = item?.category ?? 'other'
    dueDate.value = item?.dueDate ?? null
    recurring.value = Boolean(item?.recurInterval && item?.recurUnit)
    recurInterval.value = item?.recurInterval ?? 1
    recurUnit.value = item?.recurUnit ?? 'month'
    notes.value = item?.notes ?? ''
    confirmingDelete.value = false
  },
  { immediate: true },
)

const categoryItems = computed(() => PAYMENT_CATEGORIES.map((c) => ({ title: t.paymentCategories[c], value: c })))
const unitItems = computed(() => PAYMENT_RECUR_UNITS.map((u) => ({ title: t.paymentRecurUnits[u], value: u })))
const parsedCents = computed(() => parseCents(amountText.value))
const amountError = computed(() => (amountText.value.trim() !== '' && (!parsedCents.value || parsedCents.value <= 0) ? t.paymentAmountInvalid : ''))

const valid = computed(() => {
  if (!title.value.trim()) return false
  if (!parsedCents.value || parsedCents.value <= 0) return false
  if (recurring.value && (!Number.isInteger(recurInterval.value) || recurInterval.value < 1)) return false
  return true
})

function save() {
  if (!valid.value || !parsedCents.value) return
  emit('save', {
    title: title.value.trim(),
    direction: direction.value,
    amountCents: parsedCents.value,
    category: category.value,
    dueDate: dueDate.value || null,
    recurInterval: recurring.value ? recurInterval.value : null,
    recurUnit: recurring.value ? recurUnit.value : null,
    notes: notes.value.trim(),
  })
}
</script>

<template>
  <component
    :is="mdAndUp ? VDialog : VBottomSheet"
    :model-value="modelValue"
    max-width="520"
    :aria-label="payment ? t.editPayment : t.newPayment"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <v-card>
      <v-card-title>{{ payment ? t.editPayment : t.newPayment }}</v-card-title>
      <v-card-text>
        <v-chip-group
          v-model="direction"
          mandatory
          selected-class="text-primary"
          color="primary"
          class="mb-3"
          :aria-label="t.paymentDirection"
        >
          <v-chip v-for="d in PAYMENT_DIRECTIONS" :key="d" :value="d" filter variant="outlined">
            {{ t.paymentDirections[d] }}
          </v-chip>
        </v-chip-group>
        <v-text-field v-model="title" :label="t.paymentTitle" maxlength="200" autofocus />
        <v-row dense>
          <v-col cols="12" sm="6">
            <v-text-field
              v-model="amountText"
              :label="t.paymentAmount"
              :error-messages="amountError"
              inputmode="decimal"
              placeholder="12,50"
            />
          </v-col>
          <v-col cols="12" sm="6">
            <v-select v-model="category" :items="categoryItems" :label="t.paymentCategory" />
          </v-col>
        </v-row>
        <v-text-field v-model="dueDate" :label="t.paymentDueDate" type="date" clearable />
        <v-switch v-model="recurring" :label="t.paymentRecurrence" color="primary" density="compact" hide-details class="mb-2" />
        <v-row v-if="recurring" dense class="mt-1">
          <v-col cols="5">
            <v-text-field v-model.number="recurInterval" :label="t.taskRecurrenceEvery" type="number" min="1" max="120" />
          </v-col>
          <v-col cols="7">
            <v-select v-model="recurUnit" :items="unitItems" />
          </v-col>
        </v-row>
        <v-textarea v-model="notes" :label="t.paymentNotes" rows="2" auto-grow maxlength="1000" />
      </v-card-text>
      <v-card-actions>
        <template v-if="payment">
          <v-btn v-if="!confirmingDelete" color="error" variant="text" @click="confirmingDelete = true">{{ t.delete }}</v-btn>
          <template v-else>
            <v-btn color="error" variant="text" @click="confirmingDelete = false">{{ t.cancel }}</v-btn>
            <v-btn color="error" @click="emit('remove')">{{ t.confirmDelete }}</v-btn>
          </template>
        </template>
        <v-spacer />
        <v-btn variant="text" @click="emit('update:modelValue', false)">{{ t.cancel }}</v-btn>
        <v-btn color="primary" :disabled="!valid" @click="save">{{ t.save }}</v-btn>
      </v-card-actions>
    </v-card>
  </component>
</template>
