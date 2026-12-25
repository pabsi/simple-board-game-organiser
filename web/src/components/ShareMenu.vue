<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { parseDate } from '../dates'
import type { IcsSession } from '../ics'

/** Shares a scheduled session in a chat app: a dropdown of the apps' share pages, with the session as the message. */
const props = defineProps<{ session: IcsSession; gameLink?: string | null; iconOnly?: boolean }>()
const { t, d } = useI18n()
const router = useRouter()

const links = computed(() => {
  const s = props.session
  const text = [
    `${s.game_name}, ${d(parseDate(s.played_on), 'long')}`,
    `${t('sessions.fields.players')}: ${s.players.map((p) => p.name).join(', ')}`,
    s.notes ?? '',
  ].filter(Boolean).join('\n')
  // The game's page (BGG, Zacatrus…); Telegram needs a link, so a game without one shares the sessions list.
  const url = props.gameLink || new URL(router.resolve('/sessions').href, location.origin).href
  return [
    { name: 'WhatsApp', href: `https://web.whatsapp.com/send?text=${encodeURIComponent(`${text}\n${url}`)}` },
    { name: 'Telegram', href: `https://t.me/share/url?url=${encodeURIComponent(url)}&text=${encodeURIComponent(text)}` },
  ]
})
</script>

<template>
  <details class="dropdown" :class="{ 'icon-menu': iconOnly }">
    <!-- No data-tooltip: Pico draws both the tooltip and the dropdown chevron with ::after. -->
    <summary v-if="iconOnly" role="button" class="icon-button" :aria-label="t('sessions.share')">🔗</summary>
    <summary v-else role="button" class="secondary outline">🔗 {{ t('sessions.share') }}</summary>
    <ul>
      <li v-for="l in links" :key="l.name">
        <a :href="l.href" target="_blank" rel="noopener noreferrer">{{ l.name }}</a>
      </li>
    </ul>
  </details>
</template>
