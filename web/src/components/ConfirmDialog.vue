<script setup lang="ts">
/** Modal confirmation using the native <dialog> (focus trap and Escape for free). */
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ open: boolean; title: string; message: string; confirmLabel: string; busy?: boolean }>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()
const { t } = useI18n()
const dialog = ref<HTMLDialogElement>()
const titleId = useId()

watch(
  () => props.open,
  (open) => {
    if (open && !dialog.value?.open) dialog.value?.showModal()
    if (!open && dialog.value?.open) dialog.value.close()
  },
)
</script>

<template>
  <dialog ref="dialog" :aria-labelledby="titleId" @cancel.prevent="emit('cancel')">
    <article>
      <header>
        <strong :id="titleId">{{ title }}</strong>
      </header>
      <p>{{ message }}</p>
      <footer class="actions">
        <button type="button" class="secondary" :disabled="busy" @click="emit('cancel')">{{ t('common.cancel') }}</button>
        <button type="button" class="danger" :aria-busy="busy" :disabled="busy" @click="emit('confirm')">
          {{ confirmLabel }}
        </button>
      </footer>
    </article>
  </dialog>
</template>
