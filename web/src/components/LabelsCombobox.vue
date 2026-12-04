<script setup lang="ts">
/**
 * Comma-separated labels input. Suggests existing labels (R8) for the label
 * being typed, following the WAI-ARIA combobox pattern: arrows move, Enter
 * picks, Escape closes.
 */
import { computed, ref } from 'vue'
import { api } from '../api'

const model = defineModel<string>({ required: true })
const props = defineProps<{ id: string; invalid?: boolean; describedby?: string }>()

const options = ref<string[]>([])
const open = ref(false)
const active = ref(-1)
const listId = computed(() => `${props.id}-listbox`)

let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0

function load(value = model.value) {
  const parts = value.split(',').map((p) => p.trim().toLowerCase())
  const typed = parts.pop()!
  clearTimeout(timer)
  timer = setTimeout(async () => {
    const mine = ++seq
    try {
      const found = await api.listGameLabels(typed)
      if (mine !== seq) return // a newer request is in flight
      // Hide labels already entered, including the one being typed.
      options.value = found.filter((o) => o.toLowerCase() !== typed && !parts.includes(o.toLowerCase()))
      active.value = -1
      open.value = options.value.length > 0
    } catch {
      open.value = false
    }
  }, 150)
}

function pick(option: string) {
  const parts = model.value.split(',').slice(0, -1).map((p) => p.trim()).filter(Boolean)
  const next = [...parts, option].join(', ') + ', '
  model.value = next
  load(next) // model.value updates only after the parent re-renders
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    if (!open.value) return load()
    active.value = (active.value + 1) % options.value.length
  } else if (e.key === 'ArrowUp' && open.value) {
    e.preventDefault()
    active.value = active.value <= 0 ? options.value.length - 1 : active.value - 1
  } else if (e.key === 'Enter' && open.value && active.value >= 0) {
    e.preventDefault()
    pick(options.value[active.value]!)
  } else if (e.key === 'Escape' && open.value) {
    e.preventDefault()
    open.value = false
  }
}
</script>

<template>
  <div class="combobox">
    <input
      :id="id"
      v-model="model"
      type="text"
      role="combobox"
      autocomplete="off"
      maxlength="500"
      aria-autocomplete="list"
      :aria-expanded="open"
      :aria-controls="listId"
      :aria-activedescendant="open && active >= 0 ? `${listId}-${active}` : undefined"
      :aria-invalid="invalid ? 'true' : undefined"
      :aria-describedby="describedby"
      @input="load()"
      @focus="load()"
      @blur="open = false"
      @keydown="onKeydown"
    />
    <ul v-show="open" :id="listId" role="listbox" class="combobox-list">
      <li
        v-for="(option, i) in options"
        :id="`${listId}-${i}`"
        :key="option"
        role="option"
        :aria-selected="i === active"
        @mousedown.prevent="pick(option)"
      >
        {{ option }}
      </li>
    </ul>
  </div>
</template>
