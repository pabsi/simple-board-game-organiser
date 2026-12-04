<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { type Locale, SUPPORTED_LOCALES, setLocale } from '../i18n'
import { theme, toggleTheme } from '../theme'

const { t, locale } = useI18n()
const route = useRoute()
/** Each language named in itself, so it is recognisable whatever the current language. */
const LANGUAGES: Record<Locale, { flag: string; name: string }> = {
  en: { flag: '🇬🇧', name: 'English' },
  es: { flag: '🇪🇸', name: 'Español' },
  it: { flag: '🇮🇹', name: 'Italiano' },
  fr: { flag: '🇫🇷', name: 'Français' },
  de: { flag: '🇩🇪', name: 'Deutsch' },
}
const dialog = ref<HTMLDialogElement>()

function choose(code: Locale) {
  setLocale(code)
  dialog.value?.close()
}
</script>

<template>
  <div class="app-toolbar">
    <RouterLink
      to="/players"
      class="toolbar-link"
      :aria-label="t('nav.players')"
      :title="t('nav.players')"
      :aria-current="route.path === '/players' ? 'page' : undefined"
    >
      <!-- mdi-face-man, Material Design Icons (@mdi/svg 7.4.47, Apache-2.0). -->
      <svg aria-hidden="true" width="22" height="22" viewBox="0 0 24 24" fill="currentColor">
        <path d="M9,11.75A1.25,1.25 0 0,0 7.75,13A1.25,1.25 0 0,0 9,14.25A1.25,1.25 0 0,0 10.25,13A1.25,1.25 0 0,0 9,11.75M15,11.75A1.25,1.25 0 0,0 13.75,13A1.25,1.25 0 0,0 15,14.25A1.25,1.25 0 0,0 16.25,13A1.25,1.25 0 0,0 15,11.75M12,2A10,10 0 0,0 2,12A10,10 0 0,0 12,22A10,10 0 0,0 22,12A10,10 0 0,0 12,2M12,20C7.59,20 4,16.41 4,12C4,11.71 4,11.42 4.05,11.14C6.41,10.09 8.28,8.16 9.26,5.77C11.07,8.33 14.05,10 17.42,10C18.2,10 18.95,9.91 19.67,9.74C19.88,10.45 20,11.21 20,12C20,16.41 16.41,20 12,20Z" />
      </svg>
    </RouterLink>
    <RouterLink
      to="/admin"
      class="toolbar-link"
      :aria-label="t('nav.admin')"
      :title="t('nav.admin')"
      :aria-current="route.path === '/admin' ? 'page' : undefined"
    >
      <!-- mdi-cog, Material Design Icons (@mdi/svg 7.4.47, Apache-2.0). -->
      <svg aria-hidden="true" width="22" height="22" viewBox="0 0 24 24" fill="currentColor">
        <path d="M12,15.5A3.5,3.5 0 0,1 8.5,12A3.5,3.5 0 0,1 12,8.5A3.5,3.5 0 0,1 15.5,12A3.5,3.5 0 0,1 12,15.5M19.43,12.97C19.47,12.65 19.5,12.33 19.5,12C19.5,11.67 19.47,11.34 19.43,11L21.54,9.37C21.73,9.22 21.78,8.95 21.66,8.73L19.66,5.27C19.54,5.05 19.27,4.96 19.05,5.05L16.56,6.05C16.04,5.66 15.5,5.32 14.87,5.07L14.5,2.42C14.46,2.18 14.25,2 14,2H10C9.75,2 9.54,2.18 9.5,2.42L9.13,5.07C8.5,5.32 7.96,5.66 7.44,6.05L4.95,5.05C4.73,4.96 4.46,5.05 4.34,5.27L2.34,8.73C2.21,8.95 2.27,9.22 2.46,9.37L4.57,11C4.53,11.34 4.5,11.67 4.5,12C4.5,12.33 4.53,12.65 4.57,12.97L2.46,14.63C2.27,14.78 2.21,15.05 2.34,15.27L4.34,18.73C4.46,18.95 4.73,19.03 4.95,18.95L7.44,17.94C7.96,18.34 8.5,18.68 9.13,18.93L9.5,21.58C9.54,21.82 9.75,22 10,22H14C14.25,22 14.46,21.82 14.5,21.58L14.87,18.93C15.5,18.67 16.04,18.34 16.56,17.94L19.05,18.95C19.27,19.03 19.54,18.95 19.66,18.73L21.66,15.27C21.78,15.05 21.73,14.78 21.54,14.63L19.43,12.97Z" />
      </svg>
    </RouterLink>
    <button
      type="button"
      class="language-toggle"
      aria-haspopup="dialog"
      :aria-label="t('nav.language')"
      :title="t('nav.language')"
      @click="dialog?.showModal()"
    >
      <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
        <circle cx="12" cy="12" r="10" />
        <path d="M2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20" />
      </svg>
    </button>
    <button
      type="button"
      class="theme-toggle"
      :aria-label="theme === 'dark' ? t('theme.toLight') : t('theme.toDark')"
      :title="theme === 'dark' ? t('theme.toLight') : t('theme.toDark')"
      @click="toggleTheme"
    >
      <!-- SVG, not ☀/☾ text: Windows draws those as large colour emoji. -->
      <svg v-if="theme === 'dark'" aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
        <circle cx="12" cy="12" r="4" />
        <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
      </svg>
      <svg v-else aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
        <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
      </svg>
    </button>
  </div>
  <!-- Native <dialog>: focus trap and Escape for free; a click on the backdrop closes it. -->
  <dialog ref="dialog" class="language-dialog" aria-labelledby="language-dialog-title" @click.self="dialog?.close()">
    <article>
      <header>
        <button type="button" rel="prev" :aria-label="t('common.close')" @click="dialog?.close()"></button>
        <strong id="language-dialog-title">{{ t('nav.language') }}</strong>
      </header>
      <ul>
        <li v-for="code in SUPPORTED_LOCALES" :key="code">
          <button type="button" :aria-current="locale === code ? 'true' : undefined" @click="choose(code)">
            <span class="language-flag" aria-hidden="true">{{ LANGUAGES[code].flag }}</span>
            <span :lang="code">{{ LANGUAGES[code].name }}</span>
          </button>
        </li>
      </ul>
    </article>
  </dialog>
</template>
