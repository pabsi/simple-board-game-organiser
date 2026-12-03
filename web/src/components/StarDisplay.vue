<script setup lang="ts">
/** Read-only average rating: filled stars rounded to the nearest whole star, plus the number. */
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ avg: number | null; count: number }>()
const { t, n: num } = useI18n()
const filled = computed(() => Math.round(props.avg ?? 0))
const label = computed(() =>
  props.avg === null
    ? t('ratings.none')
    : t('ratings.average', { avg: num(props.avg, { maximumFractionDigits: 1 }), n: props.count }, props.count),
)
</script>

<template>
  <span class="star-display" :title="label">
    <template v-if="avg !== null">
      <span aria-hidden="true"><span class="lit">{{ '★'.repeat(filled) }}</span>{{ '★'.repeat(5 - filled) }}</span>
      <span class="visually-hidden">{{ label }}</span>
      <span aria-hidden="true" class="star-number">{{ num(avg, { maximumFractionDigits: 1 }) }}</span>
    </template>
    <span v-else class="muted">{{ t('ratings.none') }}</span>
  </span>
</template>
