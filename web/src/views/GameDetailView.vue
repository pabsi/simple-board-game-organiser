<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Game, type GameListQuery, type GameRatings, type Member, type Rater, type Session } from '../api'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ColorDot from '../components/ColorDot.vue'
import PlayerList from '../components/PlayerList.vue'
import StarDisplay from '../components/StarDisplay.vue'
import StarRating from '../components/StarRating.vue'
import { parseDate, todayISO } from '../dates'
import { useErrorMessages } from '../errors'
import { useGameFormat } from '../format'
import { isAdmin } from '../setup'

const props = defineProps<{ id: string }>()
const { t, d } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

const game = ref<Game | null>(null)
/** A link's website, e.g. "boardgamegeek.com" (links are validated as https by the API). */
// canParse: Go accepts links the browser rejects (e.g. port 99999), and new URL() would throw.
const siteOf = (link: string | null | undefined) =>
  !link ? '' : URL.canParse(link) ? new URL(link).hostname.replace(/^www\./, '') : link
const linkSite = computed(() => siteOf(game.value?.link))
const onlineSite = computed(() => siteOf(game.value?.online_game_url))
const sessions = ref<Session[]>([])
const ratings = ref<GameRatings | null>(null)
const members = ref<Member[]>([])
const ownerName = computed(() => members.value.find((m) => m.id === game.value?.owned_by)?.name)
const ratingError = ref('')
const totalMinutes = computed(() => sessions.value.reduce((sum, s) => sum + s.duration_minutes, 0))
const here = computed(() => route.fullPath)
/** The games list this page was opened from (its filters and sort ride in the URL query), for « and ». */
const list = ref<Game[]>([])
const index = computed(() => list.value.findIndex((g) => g.id === Number(props.id)))
const prev = computed(() => (index.value > 0 ? list.value[index.value - 1] : undefined))
const next = computed(() => (index.value >= 0 ? list.value[index.value + 1] : undefined))
const gameLink = (id: number) => ({ path: `/games/${id}`, query: route.query })
const logSession = computed(() => ({ path: '/sessions/new', query: { game_id: props.id, return: here.value } }))
const loading = ref(true)
const error = ref('')
const actionError = ref('')
/** The session whose notes the notes dialog shows. */
const notesOf = ref<Session | null>(null)
const notesDialog = ref<HTMLDialogElement>()
const ratingsDialog = ref<HTMLDialogElement>()
function showNotes(s: Session) {
  notesOf.value = s
  notesDialog.value?.showModal()
}
const confirmDelete = ref(false)
const deleting = ref(false)
/** Set by the game form after creating this game; cleared so reload or Back don't show it again. */
const added = ref(history.state?.added === true)
/** Set by the game form when the picture could not be downloaded; stays until the user leaves. */
const imageDownloadFailed = history.state?.imageDownloadFailed === true
if (added.value || imageDownloadFailed) history.replaceState({ ...history.state, added: false, imageDownloadFailed: false }, '')
const hideAdded = setTimeout(() => (added.value = false), 5000) // as the Admin page's NOTICE_MS
onUnmounted(() => clearTimeout(hideAdded))

onMounted(async () => {
  try {
    ;[game.value, sessions.value, ratings.value, members.value] = await Promise.all([
      api.getGame(Number(props.id)),
      api.listSessions({ game_id: Number(props.id), to: todayISO() }), // played only (R13)
      api.getGameRatings(Number(props.id)),
      api.listMembers(),
    ])
    // The server validates the query; without arrows if it rejects it, the page still works.
    list.value = await api.listGames(route.query as GameListQuery).catch(() => [])
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
})

function applyRatings(r: GameRatings) {
  ratings.value = r
  if (game.value) {
    game.value.avg_rating = r.avg_rating
    game.value.rating_count = r.rating_count
  }
}

async function setStars(rater: Rater, stars: number) {
  ratingError.value = ''
  try {
    applyRatings(await api.rateGame(Number(props.id), rater.member_id, stars))
  } catch (err) {
    ratingError.value = errorMessage(err)
  }
}

async function clearStars(rater: Rater) {
  ratingError.value = ''
  try {
    applyRatings(await api.deleteRating(Number(props.id), rater.member_id))
  } catch (err) {
    ratingError.value = errorMessage(err)
  }
}

async function setArchived(archived: boolean) {
  actionError.value = ''
  try {
    game.value = await api.updateGame(Number(props.id), { archived })
  } catch (err) {
    actionError.value = errorMessage(err)
  }
}

async function remove() {
  deleting.value = true
  actionError.value = ''
  try {
    await api.deleteGame(Number(props.id))
    confirmDelete.value = false
    await router.replace('/games')
  } catch (err) {
    confirmDelete.value = false
    actionError.value = errorMessage(err)
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <!-- replace on « and »: Back returns to the list, not through every game browsed. -->
  <p class="game-nav">
    <template v-if="prev">
      <RouterLink :to="gameLink(prev.id)" replace :data-tooltip="prev.name">
        « {{ t('common.previous') }}<span class="visually-hidden">: {{ prev.name }}</span>
      </RouterLink>
      <span aria-hidden="true">-</span>
    </template>
    <RouterLink :to="{ path: '/games', query: route.query }">{{ t('games.backToList') }}</RouterLink>
    <template v-if="next">
      <span aria-hidden="true">-</span>
      <RouterLink :to="gameLink(next.id)" replace :data-tooltip="next.name">
        {{ t('common.next') }} »<span class="visually-hidden">: {{ next.name }}</span>
      </RouterLink>
    </template>
  </p>
  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <template v-else-if="game">
    <header class="page-header">
      <Transition name="fade" appear>
        <article v-if="added" class="notice success" role="status">
          <span>{{ t('games.added') }}</span>
          <RouterLink v-if="isAdmin" to="/games/new" role="button">{{ t('games.addAnother') }}</RouterLink>
        </article>
      </Transition>
      <article v-if="imageDownloadFailed" class="notice" role="status">{{ t('games.imageDownloadFailed') }}</article>
      <article class="title-card game-title">
        <hgroup>
          <h1>{{ game.name }}</h1>
          <p>
            {{ game.last_played_on ? t('games.lastPlayedOn', { date: d(parseDate(game.last_played_on), 'short') }) : t('games.neverPlayed') }}
            <span v-if="game.archived_at" class="badge muted">{{ t('games.archived') }}</span>
          </p>
        </hgroup>
        <div v-if="isAdmin" class="actions">
          <RouterLink
            :to="{ path: `/games/${game.id}/edit`, query: route.query }"
            role="button"
            class="icon-button"
            :aria-label="t('common.edit')"
            :data-tooltip="t('common.edit')"
          >✏️</RouterLink>
          <button
            type="button"
            class="icon-button"
            :aria-label="game.archived_at ? t('games.restore') : t('games.archive')"
            :data-tooltip="game.archived_at ? t('games.restore') : t('games.archive')"
            @click="setArchived(!game.archived_at)"
          >{{ game.archived_at ? '📤' : '📥' }}</button>
          <!-- aria-disabled, not disabled, so the reason still shows on hover. -->
          <button
            type="button"
            class="icon-button"
            :aria-label="t('common.delete')"
            :data-tooltip="game.session_count > 0 ? t('games.cannotDelete') : t('common.delete')"
            :aria-disabled="game.session_count > 0 ? 'true' : undefined"
            @click="game.session_count > 0 || (confirmDelete = true)"
          >🗑️</button>
        </div>
      </article>
    </header>
    <p v-if="actionError" role="alert" class="error">{{ actionError }}</p>

    <!-- Details beside the cover, links last; labels below. On narrow screens only the emojis show
         (names still read by screen readers), in two rows of four, each emoji over its value. -->
    <div class="game-overview">
      <!-- Boxed like the games grid's covers. -->
      <span v-if="game.image" class="cover-box">
        <img :src="game.image" :alt="t('games.coverOf', { name: game.name })" referrerpolicy="no-referrer" />
      </span>
      <dl class="details">
        <template v-if="game.owned_by !== null">
          <dt>
            <span aria-hidden="true">👤</span><span class="wide-only">&nbsp;{{ t('games.fields.ownedBy') }}</span>
            <span class="narrow-only visually-hidden">{{ t('games.fields.ownedBy') }}</span>
          </dt>
          <dd>{{ ownerName }}</dd>
        </template>
        <dt>
          <span aria-hidden="true">👥</span><span class="wide-only">&nbsp;{{ t('games.fields.players') }}</span>
          <span class="narrow-only visually-hidden">{{ t('games.fields.players') }}</span>
        </dt>
        <dd>{{ fmt.players(game.min_players, game.max_players) }}</dd>
        <dt>
          <span aria-hidden="true">🕒</span><span class="wide-only">&nbsp;{{ t('games.fields.estMinutes') }}</span>
          <span class="narrow-only visually-hidden">{{ t('games.fields.estMinutes') }}</span>
        </dt>
        <dd>{{ fmt.duration(game.est_minutes) }}</dd>
        <dt>
          <span aria-hidden="true">⏱️</span><span class="wide-only">&nbsp;{{ t('games.avgDuration') }}</span>
          <span class="narrow-only visually-hidden">{{ t('games.avgDuration') }}</span>
        </dt>
        <dd>{{ fmt.duration(game.avg_minutes) }}</dd>
        <dt>
          <span aria-hidden="true">⭐</span><span class="wide-only">&nbsp;{{ t('ratings.title') }}</span>
          <span class="narrow-only visually-hidden">{{ t('ratings.title') }}</span>
        </dt>
        <dd>
          <button type="button" class="rating-button" aria-haspopup="dialog" @click="ratingsDialog?.showModal()">
            <StarDisplay v-if="game.avg_rating !== null" :avg="game.avg_rating" :count="game.rating_count" />
            <template v-else><span aria-hidden="true">—</span><span class="visually-hidden">{{ t('ratings.none') }}</span></template>
          </button>
        </dd>
        <dt>
          <span aria-hidden="true">🔗</span><span class="wide-only">&nbsp;{{ t('games.fields.link') }}</span>
          <span class="narrow-only visually-hidden">{{ t('games.fields.link') }}</span>
        </dt>
        <dd>
          <a
            v-if="game.link"
            :href="game.link"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('games.viewOn', { site: linkSite })"
          ><span class="wide-only">{{ t('games.viewOn', { site: linkSite }) }}&nbsp;</span>↗</a>
          <template v-else>—</template>
        </dd>
        <dt>
          <span aria-hidden="true">🕹️</span><span class="wide-only">&nbsp;{{ t('games.playOnline') }}</span>
          <span class="narrow-only visually-hidden">{{ t('games.playOnline') }}</span>
        </dt>
        <dd>
          <a
            v-if="game.online_game_url"
            :href="game.online_game_url"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('games.playOn', { site: onlineSite })"
          ><span class="wide-only">{{ t('games.playOn', { site: onlineSite }) }}&nbsp;</span>↗</a>
          <template v-else>—</template>
        </dd>
      </dl>
    </div>
    <dl class="details icon-details">
      <dt :data-tooltip="t('games.fields.labels')"><span aria-hidden="true">🏷️</span><span class="visually-hidden">{{ t('games.fields.labels') }}</span></dt>
      <dd>
        <ul v-if="game.labels.length" class="label-chips">
          <li v-for="l in game.labels" :key="l"><RouterLink :to="{ path: '/games', query: { label: l } }">{{ l }}</RouterLink></li>
        </ul>
        <template v-else>—</template>
      </dd>
    </dl>

    <section v-if="game.notes">
      <h2>{{ t('games.fields.notes') }}</h2>
      <p class="notes">{{ game.notes }}</p>
    </section>

    <section>
      <header class="page-header">
        <article class="title-card">
          <hgroup>
            <h3>{{ t('sessions.title') }}</h3>
            <p v-if="sessions.length > 0">{{ t('sessions.summary', { n: sessions.length, time: fmt.duration(totalMinutes) }, sessions.length) }}</p>
          </hgroup>
          <div v-if="isAdmin && !game.archived_at && sessions.length > 0" class="actions">
            <RouterLink
            :to="logSession"
            role="button"
            class="icon-button"
            :aria-label="t('sessions.add')"
            :data-tooltip="t('sessions.add')"
          >📝➕</RouterLink>
          </div>
        </article>
      </header>
      <p v-if="sessions.length === 0" class="muted">
        {{ t('games.noSessions') }}
        <RouterLink v-if="isAdmin && !game.archived_at" :to="logSession">{{ t('games.logFirstSession') }}</RouterLink>
      </p>
      <template v-else>
        <table class="responsive striped game-sessions">
          <thead>
            <tr>
              <th scope="col">{{ t('sessions.fields.playedOn') }}</th>
              <th scope="col">{{ t('sessions.fields.players') }}</th>
              <th scope="col">{{ t('sessions.fields.duration') }}</th>
              <th scope="col" class="notes-icon">{{ t('sessions.fields.notes') }}</th>
              <th v-if="isAdmin" scope="col">{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in sessions" :key="s.id">
              <td>
                {{ d(parseDate(s.played_on), 'short') }}<span class="narrow-only"> ({{ fmt.duration(s.duration_minutes) }})</span>
              </td>
              <td><PlayerList :players="s.players" /></td>
              <td>{{ fmt.duration(s.duration_minutes) }}</td>
              <td class="notes-icon">
                <button
                  v-if="s.notes"
                  type="button"
                  class="icon-button"
                  aria-haspopup="dialog"
                  :aria-label="t('sessions.fields.notes')"
                  :data-tooltip="t('sessions.fields.notes')"
                  @click="showNotes(s)"
                >📄</button>
              </td>
              <td v-if="isAdmin">
                <RouterLink
                  :to="{ path: `/sessions/${s.id}/edit`, query: { return: here } }"
                  role="button"
                  class="icon-button"
                  :aria-label="t('common.edit')"
                  :data-tooltip="t('common.edit')"
                >✏️</RouterLink>
              </td>
            </tr>
          </tbody>
        </table>
      </template>
    </section>


    <!-- The ratings, opened from the rating under the cover; admins rate here. -->
    <dialog ref="ratingsDialog" aria-labelledby="ratings-dialog-title" @click.self="ratingsDialog?.close()">
      <article v-if="ratings">
        <header>
          <button type="button" rel="prev" :aria-label="t('common.close')" @click="ratingsDialog?.close()"></button>
          <strong id="ratings-dialog-title">{{ t('ratings.title') }}</strong>
        </header>
        <p v-if="ratingError" role="alert" class="error">{{ ratingError }}</p>
        <p v-if="ratings.members.length === 0" class="muted">{{ t('ratings.playFirst') }}</p>
        <table v-else class="responsive ratings-table">
          <thead>
            <tr>
              <th scope="col">{{ t('ratings.member') }}</th>
              <th scope="col">{{ t('ratings.plays') }}</th>
              <th scope="col">{{ t('ratings.stars') }}</th>
              <th v-if="isAdmin" scope="col"><span class="visually-hidden">{{ t('common.actions') }}</span></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in ratings.members" :key="r.member_id" :class="{ 'is-archived': r.archived }">
              <td><ColorDot :color="r.color" />{{ r.name }}</td>
              <td>
                <span class="wide-only">{{ r.plays }}</span>
                <span class="narrow-only muted">({{ t('ratings.playedTimes', { n: r.plays }, r.plays) }})</span>
              </td>
              <td>
                <StarRating
                  :id="`rating-${r.member_id}`"
                  :model-value="r.stars"
                  :label="t('ratings.ratingBy', { name: r.name })"
                  :disabled="!isAdmin || !r.can_rate"
                  @update:model-value="setStars(r, $event)"
                />
                <small v-if="!r.can_rate" class="muted">{{ t('ratings.keptHint') }}</small>
              </td>
              <td v-if="isAdmin">
                <button
                  v-if="r.stars !== null"
                  type="button"
                  class="icon-button"
                  :aria-label="t('ratings.clear')"
                  :data-tooltip="t('ratings.clear')"
                  @click="clearStars(r)"
                >🗑️</button>
              </td>
            </tr>
          </tbody>
        </table>
      </article>
    </dialog>

    <!-- Native <dialog>: focus trap and Escape for free; a click on the backdrop closes it. -->
    <dialog ref="notesDialog" class="notes-dialog" aria-labelledby="notes-dialog-title" @click.self="notesDialog?.close()">
      <article v-if="notesOf">
        <header>
          <button type="button" rel="prev" :aria-label="t('common.close')" @click="notesDialog?.close()"></button>
          <strong id="notes-dialog-title">{{ notesOf.game_name }}, {{ d(parseDate(notesOf.played_on), 'short') }}</strong>
        </header>
        <p>{{ notesOf.notes }}</p>
      </article>
    </dialog>

    <ConfirmDialog
      :open="confirmDelete"
      :title="t('games.deleteTitle')"
      :message="t('games.deleteMessage', { name: game.name })"
      :confirm-label="t('common.delete')"
      :busy="deleting"
      @cancel="confirmDelete = false"
      @confirm="remove"
    />
  </template>
</template>
