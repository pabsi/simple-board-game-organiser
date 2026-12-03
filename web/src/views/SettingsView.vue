<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError, type Member, type MemberPatch } from '../api'
import ColorDot from '../components/ColorDot.vue'
import LanguageSelect from '../components/LanguageSelect.vue'
import { nextColor } from '../colors'
import { useErrorMessages } from '../errors'

const { t, d } = useI18n()
const { errorMessage, fieldMessage } = useErrorMessages()

const members = ref<Member[]>([])
const loading = ref(true)
const loadError = ref('')
const actionError = ref('')

const editingId = ref<number | null>(null)
const editName = ref('')
const editError = ref('')

const newName = ref('')
const newColor = ref('')
const newError = ref('')
const adding = ref(false)

const activeCount = computed(() => members.value.filter((m) => !m.archived_at).length)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    members.value = await api.listMembers()
    newColor.value = nextColor(members.value.map((m) => m.color))
  } catch (err) {
    loadError.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

function replace(updated: Member) {
  members.value = members.value
    .map((m) => (m.id === updated.id ? updated : m))
    .sort((a, b) => a.name.localeCompare(b.name))
}

async function patch(member: Member, p: MemberPatch): Promise<boolean> {
  actionError.value = ''
  try {
    replace(await api.updateMember(member.id, p))
    return true
  } catch (err) {
    actionError.value = errorMessage(err)
    return false
  }
}

function startEdit(member: Member) {
  editingId.value = member.id
  editName.value = member.name
  editError.value = ''
}

async function saveEdit(member: Member) {
  editError.value = ''
  try {
    replace(await api.updateMember(member.id, { name: editName.value.trim() }))
    editingId.value = null
  } catch (err) {
    editError.value =
      err instanceof ApiError && err.code === 'validation_failed' ? fieldMessage(err.fields.name) : errorMessage(err)
  }
}

async function addMember() {
  newError.value = ''
  adding.value = true
  try {
    const created = await api.createMember({ name: newName.value.trim(), color: newColor.value })
    members.value = [...members.value, created].sort((a, b) => a.name.localeCompare(b.name))
    newName.value = ''
    newColor.value = nextColor(members.value.map((m) => m.color))
  } catch (err) {
    newError.value =
      err instanceof ApiError && err.code === 'validation_failed' ? fieldMessage(err.fields.name) : errorMessage(err)
  } finally {
    adding.value = false
  }
}

onMounted(load)
</script>

<template>
  <h1>{{ t('settings.title') }}</h1>

  <section>
    <h2>{{ t('settings.membersHeading') }}</h2>
    <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
    <p v-else-if="loadError" role="alert">{{ loadError }}</p>
    <template v-else>
      <p v-if="actionError" role="alert">{{ actionError }}</p>
      <table class="responsive">
        <thead>
          <tr>
            <th scope="col">{{ t('members.name') }}</th>
            <th scope="col">{{ t('members.color') }}</th>
            <th scope="col">{{ t('members.status') }}</th>
            <th scope="col"><span class="visually-hidden">{{ t('common.actions') }}</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="m in members" :key="m.id" :class="{ 'is-archived': m.archived_at }">
            <td>
              <form v-if="editingId === m.id" class="form-row" @submit.prevent="saveEdit(m)">
                <label class="grow">
                  <input
                    v-model="editName"
                    type="text"
                    maxlength="50"
                    :aria-label="t('members.name')"
                    :aria-invalid="editError ? 'true' : undefined"
                  />
                  <small v-if="editError">{{ editError }}</small>
                </label>
                <div class="actions">
                  <button type="submit">{{ t('common.save') }}</button>
                  <button type="button" class="secondary outline" @click="editingId = null">
                    {{ t('common.cancel') }}
                  </button>
                </div>
              </form>
              <template v-else><ColorDot :color="m.color" />{{ m.name }}</template>
            </td>
            <td>
              <input
                type="color"
                :value="m.color ?? '#888888'"
                :aria-label="t('members.colorFor', { name: m.name })"
                @change="patch(m, { color: ($event.target as HTMLInputElement).value })"
              />
            </td>
            <td>
              <template v-if="m.archived_at">
                {{ t('members.archivedOn', { date: d(new Date(m.archived_at), 'short') }) }}
              </template>
              <template v-else>{{ t('members.active') }}</template>
            </td>
            <td>
              <div v-if="editingId !== m.id" class="actions">
                <button type="button" class="secondary outline" @click="startEdit(m)">{{ t('common.rename') }}</button>
                <button
                  v-if="!m.archived_at"
                  type="button"
                  class="secondary outline"
                  :disabled="activeCount <= 1"
                  :title="activeCount <= 1 ? t('errors.last_active_member') : undefined"
                  @click="patch(m, { archived: true })"
                >
                  {{ t('members.archive') }}
                </button>
                <button v-else type="button" class="secondary outline" @click="patch(m, { archived: false })">
                  {{ t('members.unarchive') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <p class="muted"><small>{{ t('members.archiveHint') }}</small></p>

      <h3>{{ t('members.addHeading') }}</h3>
      <form class="form-row" novalidate @submit.prevent="addMember">
        <label class="grow">
          {{ t('members.name') }}
          <input v-model="newName" type="text" maxlength="50" autocomplete="off" :aria-invalid="newError ? 'true' : undefined" />
          <small v-if="newError">{{ newError }}</small>
        </label>
        <label>
          {{ t('members.color') }}
          <input v-model="newColor" type="color" />
        </label>
        <div class="button-cell">
          <button type="submit" :aria-busy="adding" :disabled="adding">{{ t('common.add') }}</button>
        </div>
      </form>
    </template>
  </section>

  <section>
    <h2>{{ t('settings.languageHeading') }}</h2>
    <LanguageSelect />
  </section>
</template>
