<script setup lang="ts">
/** Read-only average rating: the number and one star. */
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ avg: number | null; count: number }>()
const { t, n: num } = useI18n()
const label = computed(() =>
  props.avg === null
    ? t('ratings.none')
    : t('ratings.average', { avg: num(props.avg, { maximumFractionDigits: 1 }), n: props.count }, props.count),
)
</script>

<template>
  <span class="star-display" :title="label">
    <template v-if="avg !== null">
      <span class="visually-hidden">{{ label }}</span>
      <span aria-hidden="true" class="star-number">{{ num(avg, { maximumFractionDigits: 1 }) }}</span>
      <span aria-hidden="true" class="lit">★</span>
    </template>
    <span v-else class="muted">{{ t('ratings.none') }}</span>
  </span>
</template>
