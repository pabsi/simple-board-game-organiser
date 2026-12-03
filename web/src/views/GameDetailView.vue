<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, type Game } from '../api'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { useErrorMessages } from '../errors'
import { useGameFormat } from '../format'

const props = defineProps<{ id: string }>()
const { t, d } = useI18n()
const router = useRouter()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

const game = ref<Game | null>(null)
const loading = ref(true)
const error = ref('')
const actionError = ref('')
const confirmDelete = ref(false)
const deleting = ref(false)

onMounted(async () => {
  try {
    game.value = await api.getGame(Number(props.id))
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
})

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
  <p><RouterLink to="/games">← {{ t('games.backToList') }}</RouterLink></p>
  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <template v-else-if="game">
    <header class="page-header">
      <hgroup>
        <h1>{{ game.name }}</h1>
        <p>
          <span v-if="game.is_coop" class="badge">{{ t('games.coop') }}</span>
          <span v-if="game.portable" class="badge">{{ t('games.portable') }}</span>
          <span v-if="game.archived_at" class="badge muted">{{ t('games.archived') }}</span>
        </p>
      </hgroup>
      <div class="actions">
        <RouterLink :to="`/games/${game.id}/edit`" role="button">{{ t('common.edit') }}</RouterLink>
        <button v-if="!game.archived_at" type="button" class="secondary outline" @click="setArchived(true)">
          {{ t('games.archive') }}
        </button>
        <button v-else type="button" class="secondary outline" @click="setArchived(false)">{{ t('games.restore') }}</button>
        <button v-if="game.session_count === 0" type="button" class="danger outline" @click="confirmDelete = true">
          {{ t('common.delete') }}
        </button>
      </div>
    </header>
    <p v-if="actionError" role="alert" class="error">{{ actionError }}</p>
    <p v-if="game.session_count > 0" class="muted">
      <small>{{ t('games.cannotDelete', { n: game.session_count }, game.session_count) }}</small>
    </p>

    <dl class="details">
      <dt>{{ t('games.fields.type') }}</dt>
      <dd>{{ game.type ?? '—' }}</dd>
      <dt>{{ t('games.fields.players') }}</dt>
      <dd>{{ fmt.players(game.min_players, game.max_players) }}</dd>
      <dt>{{ t('games.fields.estMinutes') }}</dt>
      <dd>{{ fmt.duration(game.est_minutes) }}</dd>
      <dt>{{ t('games.fields.year') }}</dt>
      <dd>{{ game.year ?? '—' }}</dd>
      <dt>{{ t('games.fields.isCoop') }}</dt>
      <dd>{{ game.is_coop ? t('common.yes') : t('common.no') }}</dd>
      <dt>{{ t('games.fields.portable') }}</dt>
      <dd>{{ game.portable ? t('common.yes') : t('common.no') }}</dd>
      <dt>{{ t('games.fields.bggLink') }}</dt>
      <dd>
        <a v-if="game.bgg_link" :href="game.bgg_link" target="_blank" rel="noopener noreferrer">
          {{ t('games.viewOnBgg') }} ↗
        </a>
        <template v-else>—</template>
      </dd>
      <dt>{{ t('games.addedOn') }}</dt>
      <dd>{{ d(new Date(game.created_at), 'short') }}</dd>
    </dl>

    <section v-if="game.notes">
      <h2>{{ t('games.fields.notes') }}</h2>
      <p class="notes">{{ game.notes }}</p>
    </section>

    <section>
      <h2>{{ t('games.sessionsAndRatings') }}</h2>
      <p class="muted">{{ t('games.comingSoon') }}</p>
    </section>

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
