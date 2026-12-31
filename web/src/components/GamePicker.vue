<script setup lang="ts">
/** Menu buttons that pick a game to play: any active one, or one that needs playing. */
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Game } from '../api'
import { useErrorMessages } from '../errors'
import { useGameFormat } from '../format'

const { t } = useI18n()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

const dialog = ref<HTMLDialogElement>()
const title = ref('')
const picked = ref<Game | null>(null)
const message = ref('')

/**
 * Only games you own. Random game!: any active one. Clean the dust!: an unplayed one, or else one of
 * the 5 played least (random order breaks ties at the cut, not the name).
 */
async function pick(kind: 'random' | 'dust') {
  title.value = t(kind === 'random' ? 'home.randomGame' : 'home.cleanDust')
  picked.value = null
  message.value = ''
  try {
    const games = (await api.listGames()).filter((g) => g.owned_by === null) // active games only
    const unplayed = games.filter((g) => g.session_count === 0)
    const leastPlayed = () =>
      games
        .map((g) => ({ g, r: Math.random() }))
        .sort((a, b) => a.g.session_count - b.g.session_count || a.r - b.r)
        .slice(0, 5)
        .map((x) => x.g)
    const pool = kind === 'random' ? games : unplayed.length ? unplayed : leastPlayed()
    if (pool.length) picked.value = pool[Math.floor(Math.random() * pool.length)]!
    else message.value = t('sessions.noGames')
  } catch (err) {
    message.value = errorMessage(err)
  }
  dialog.value?.showModal()
}
</script>

<template>
  <li>
    <button type="button" class="random-game" aria-haspopup="dialog" @click="pick('random')">{{ t('home.randomGame') }}</button>
  </li>
  <li>
    <button type="button" class="dust" aria-haspopup="dialog" @click="pick('dust')">{{ t('home.cleanDust') }}</button>
    <!-- Native <dialog>: focus trap and Escape for free; a click on the backdrop closes it.
         Teleported out of the menu so the menu's button styles do not reach it. -->
    <Teleport to="body">
    <dialog ref="dialog" class="pick-dialog" aria-labelledby="pick-dialog-title" @click.self="dialog?.close()">
      <article>
        <header>
          <button type="button" rel="prev" :aria-label="t('common.close')" @click="dialog?.close()"></button>
          <strong id="pick-dialog-title">{{ title }}</strong>
        </header>
        <template v-if="picked">
          <h2><RouterLink :to="`/games/${picked.id}`" @click="dialog?.close()">{{ picked.name }}</RouterLink></h2>
          <!-- Boxed like the game page's cover. -->
          <span v-if="picked.image" class="cover-box">
            <img :src="picked.image" :alt="t('games.coverOf', { name: picked.name })" referrerpolicy="no-referrer" />
          </span>
          <dl class="details">
            <dt>{{ t('games.fields.labels') }}</dt>
            <dd>{{ picked.labels.join(', ') || '—' }}</dd>
            <dt>{{ t('games.fields.players') }}</dt>
            <dd>{{ fmt.players(picked.min_players, picked.max_players) }}</dd>
            <dt>{{ t('games.fields.estMinutes') }}</dt>
            <dd>{{ fmt.duration(picked.est_minutes) }}</dd>
            <dt>{{ t('games.avgDuration') }}</dt>
            <dd>{{ fmt.duration(picked.avg_minutes) }}</dd>
          </dl>
        </template>
        <p v-else role="alert">{{ message }}</p>
      </article>
    </dialog>
    </Teleport>
  </li>
</template>
