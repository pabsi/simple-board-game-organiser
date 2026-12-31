<script setup lang="ts">
/**
 * 1–5 star input built on a radio group, so it works with the keyboard
 * (arrow keys) and screen readers. Emits the chosen value; the parent saves it.
 * clearable: picking the chosen star again emits 0 (none).
 */
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ id: string; modelValue: number | null; label: string; disabled?: boolean; clearable?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [number] }>()
const { t } = useI18n()
const hover = ref<number | null>(null)

/** The parent saves, then updates modelValue; until then the radios show modelValue, so a failed save can be retried. */
function onChange(e: Event, n: number) {
  emit('update:modelValue', n)
  ;(e.target as HTMLInputElement).checked = props.modelValue === n
}

function lit(n: number) {
  return n <= (hover.value ?? props.modelValue ?? 0)
}
</script>

<template>
  <fieldset class="star-rating" :disabled="disabled" @mouseleave="hover = null">
    <legend class="visually-hidden">{{ label }}</legend>
    <template v-for="n in 5" :key="n">
      <input
        :id="`${id}-${n}`"
        type="radio"
        class="visually-hidden"
        :name="id"
        :value="n"
        :checked="modelValue === n"
        @change="onChange($event, n)"
        @click="clearable && modelValue === n && emit('update:modelValue', 0)"
      />
      <label :for="`${id}-${n}`" :class="{ lit: lit(n) }" :title="t('ratings.nStars', { n }, n)" @mouseenter="hover = disabled ? null : n">
        <span aria-hidden="true">★</span>
        <span class="visually-hidden">{{ t('ratings.nStars', { n }, n) }}</span>
      </label>
    </template>
  </fieldset>
</template>
