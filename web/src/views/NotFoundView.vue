<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <article>
    <h1>{{ t('notFound.heading') }}</h1>
    <RouterLink to="/">{{ t('notFound.back') }}</RouterLink>
  </article>
</template>
