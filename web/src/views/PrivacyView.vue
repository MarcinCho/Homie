<script setup lang="ts">
import BrandLogo from '../components/BrandLogo.vue'
import NoteCard from '../components/notebook/NoteCard.vue'
import { t } from '../messages'
</script>

<template>
  <v-main class="d-flex flex-column align-center justify-center pa-4">
    <BrandLogo :height="40" class="mb-6" style="max-width: 70vw" />
    <NoteCard :title="t.privacyTitle" title-tag="h1" class="legal-card">
      <p class="text-body-2 text-medium-emphasis mb-4">{{ t.privacyIntro }}</p>
      <section v-for="(p, i) in t.privacyPoints" :key="i" class="mb-3">
        <h2 class="text-subtitle-1">{{ p.title }}</h2>
        <p class="text-body-2 text-medium-emphasis">{{ p.text }}</p>
      </section>
    </NoteCard>
  </v-main>
</template>

<style scoped>
.legal-card { width: 640px; max-width: 92vw; }
</style>
