<script setup lang="ts">
/**
 * Labels input. A comma, Enter, picking a suggestion or leaving the field
 * turns the typed text into a removable chip. Suggests existing labels (R8)
 * following the WAI-ARIA combobox pattern: arrows move, Enter picks, Escape
 * closes.
 */
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api'

const model = defineModel<string[]>({ required: true })
const props = defineProps<{ id: string; invalid?: boolean; describedby?: string }>()
const { t } = useI18n()

const text = ref('')
const options = ref<string[]>([])
const open = ref(false)
const active = ref(-1)
const listId = computed(() => `${props.id}-listbox`)

let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0
onUnmounted(() => clearTimeout(timer))

/** Adds labels as chips, skipping blanks and case-insensitive duplicates. */
function add(labels: string[]) {
  const next = [...model.value]
  for (const raw of labels) {
    const label = raw.trim()
    if (label && !next.some((l) => l.toLowerCase() === label.toLowerCase())) next.push(label)
  }
  model.value = next
}

function remove(label: string) {
  model.value = model.value.filter((l) => l !== label)
}

/** Turns everything before the last comma into chips (also handles pasted lists). */
function onInput() {
  const parts = text.value.split(',')
  if (parts.length > 1) {
    text.value = parts.pop()!
    add(parts)
  }
  load()
}

function commit() {
  add([text.value])
  text.value = ''
}

function load() {
  const typed = text.value.trim().toLowerCase()
  clearTimeout(timer)
  timer = setTimeout(async () => {
    const mine = ++seq
    try {
      const found = await api.listGameLabels(typed)
      if (mine !== seq) return // a newer request is in flight
      // Read now, not before the delay: the parent updates the model asynchronously after add().
      const chosen = model.value.map((l) => l.toLowerCase())
      // Hide labels already chosen, and the exact one being typed.
      options.value = found.filter((o) => o.toLowerCase() !== typed && !chosen.includes(o.toLowerCase()))
      active.value = -1
      open.value = options.value.length > 0
    } catch {
      open.value = false
    }
  }, 150)
}

function pick(option: string) {
  text.value = ''
  add([option])
  options.value = options.value.filter((o) => o !== option) // at once, before the list reloads
  active.value = -1
  open.value = options.value.length > 0
  load()
}

function onBlur() {
  // Drop a pending or in-flight load, or it reopens the list after focus has left.
  clearTimeout(timer)
  seq++
  open.value = false
  commit() // so a label typed without a comma is kept when saving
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
  } else if (e.key === 'Enter' && text.value.trim()) {
    e.preventDefault() // add the label instead of submitting the form
    commit()
    load()
  } else if (e.key === 'Escape' && open.value) {
    e.preventDefault()
    open.value = false
  }
}
</script>

<template>
  <div class="labels-input">
    <div class="combobox">
      <input
        :id="id"
        v-model="text"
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
        @input="onInput"
        @focus="load()"
        @blur="onBlur"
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
    <ul v-if="model.length" class="label-chips">
      <li v-for="label in model" :key="label">
        <mark>
          {{ label }}
          <button type="button" :aria-label="t('games.removeLabel', { label })" @click="remove(label)">×</button>
        </mark>
      </li>
    </ul>
  </div>
</template>
