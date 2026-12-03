<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const status = ref<'checking' | 'ok' | 'down'>('checking')

onMounted(async () => {
  try {
    const res = await fetch('/healthz')
    status.value = res.ok ? 'ok' : 'down'
  } catch {
    status.value = 'down'
  }
})
</script>

<template>
  <article>
    <h1>{{ t('home.heading') }}</h1>
    <p>{{ t('home.intro') }}</p>
    <div class="actions">
      <RouterLink to="/sessions/new" role="button">{{ t('sessions.add') }}</RouterLink>
      <RouterLink to="/games/new" role="button" class="secondary">{{ t('games.add') }}</RouterLink>
    </div>
    <footer>
      {{ t('home.serverStatus') }}:
      <strong :data-status="status">
        {{
          status === 'checking'
            ? t('home.statusChecking')
            : status === 'ok'
              ? t('home.statusOk')
              : t('home.statusDown')
        }}
      </strong>
    </footer>
  </article>
</template>
