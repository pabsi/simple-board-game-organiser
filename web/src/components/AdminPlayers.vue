<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError, type Member, type MemberPatch } from '../api'
import ColorDot from './ColorDot.vue'
import ConfirmDialog from './ConfirmDialog.vue'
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
const newFamily = ref(false)
const newError = ref('')
const adding = ref(false)
const addDialog = ref<HTMLDialogElement>()

/** The archived player the delete dialog asks about. */
const toDelete = ref<Member | null>(null)
const deleting = ref(false)

const activeCount = computed(() => members.value.filter((m) => !m.archived_at).length)
/** Active family first, then active others, then everyone archived; each table only when it has players. */
const groups = computed(() => {
  const active = members.value.filter((m) => !m.archived_at)
  return [
    { key: 'family', title: '', folded: false, members: active.filter((m) => m.family_member) },
    { key: 'others', title: t('players.others'), folded: true, members: active.filter((m) => !m.family_member) },
    { key: 'archived', title: t('players.archived'), folded: true, members: members.value.filter((m) => m.archived_at) },
  ].filter((g) => g.members.length > 0)
})

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    members.value = await api.listMembers()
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

/** Rename swaps the row's button and form, so focus moves along or keyboard users lose their place. */
function focusAfterRender(id: string) {
  nextTick(() => document.getElementById(id)?.focus())
}

function startEdit(member: Member) {
  editingId.value = member.id
  editName.value = member.name
  editError.value = ''
  focusAfterRender(`member-name-${member.id}`)
}

function stopEdit(member: Member) {
  editingId.value = null
  focusAfterRender(`rename-${member.id}`)
}

async function saveEdit(member: Member) {
  editError.value = ''
  try {
    replace(await api.updateMember(member.id, { name: editName.value.trim() }))
    stopEdit(member)
  } catch (err) {
    editError.value =
      err instanceof ApiError && err.code === 'validation_failed' ? fieldMessage(err.fields.name) : errorMessage(err)
  }
}

function openAdd() {
  newName.value = ''
  newError.value = ''
  newColor.value = nextColor(members.value.map((m) => m.color))
  newFamily.value = false
  addDialog.value?.showModal()
}

async function addMember() {
  newError.value = ''
  adding.value = true
  try {
    const created = await api.createMember({ name: newName.value.trim(), color: newColor.value, family_member: newFamily.value })
    members.value = [...members.value, created].sort((a, b) => a.name.localeCompare(b.name))
    addDialog.value?.close()
  } catch (err) {
    newError.value =
      err instanceof ApiError && err.code === 'validation_failed' ? fieldMessage(err.fields.name) : errorMessage(err)
  } finally {
    adding.value = false
  }
}

/** Only archived players with no sessions, ratings or owned games; the API says which (409 member_has_history). */
async function remove(member: Member) {
  actionError.value = ''
  deleting.value = true
  try {
    await api.deleteMember(member.id)
    members.value = members.value.filter((m) => m.id !== member.id)
  } catch (err) {
    actionError.value = errorMessage(err)
  } finally {
    deleting.value = false
    toDelete.value = null
  }
}

onMounted(load)
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <h2>{{ t('players.title') }}</h2>
      <div class="actions">
        <button
          type="button"
          class="icon-button"
          :aria-label="t('members.addHeading')"
          :data-tooltip="t('members.addHeading')"
          data-placement="bottom"
          :disabled="loading"
          @click="openAdd"
        >👤➕</button>
      </div>
    </article>
  </header>

  <section>
    <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
    <p v-else-if="loadError" role="alert">{{ loadError }}</p>
    <template v-else>
      <p v-if="actionError" role="alert">{{ actionError }}</p>
      <!-- Active family always shown; other and archived players folded in accordions. -->
      <component :is="g.folded ? 'details' : 'div'" v-for="g in groups" :key="g.key" :class="{ accordion: g.folded }">
        <summary v-if="g.folded">{{ g.title }}</summary>
        <table class="responsive compact players-table">
          <thead>
            <tr>
              <th scope="col">{{ t('members.name') }}</th>
              <th scope="col">{{ t('members.color') }}</th>
              <th scope="col">{{ t('members.status') }}</th>
              <th scope="col">{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="m in g.members" :key="m.id" :class="{ 'is-archived': m.archived_at }">
              <td>
                <form v-if="editingId === m.id" class="form-row" @submit.prevent="saveEdit(m)">
                  <label class="grow">
                    <input
                      :id="`member-name-${m.id}`"
                      v-model="editName"
                      type="text"
                      maxlength="50"
                      :aria-label="t('members.name')"
                      :aria-invalid="editError ? 'true' : undefined"
                    />
                    <small v-if="editError">{{ editError }}</small>
                  </label>
                  <div class="actions">
                    <button type="submit" class="icon-button" :aria-label="t('common.save')" :data-tooltip="t('common.save')">💾</button>
                    <button type="button" class="icon-button" :aria-label="t('common.cancel')" :data-tooltip="t('common.cancel')" @click="stopEdit(m)">🚫</button>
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
                <!-- Icon buttons; aria-disabled, not disabled, so the reason still shows on hover. -->
                <div v-if="editingId !== m.id" class="actions">
                  <button
                    :id="`rename-${m.id}`"
                    type="button"
                    class="icon-button"
                    :aria-label="t('common.rename')"
                    :data-tooltip="t('common.rename')"
                    @click="startEdit(m)"
                  >✏️</button>
                  <button
                    v-if="!m.archived_at"
                    type="button"
                    class="icon-button"
                    :aria-label="t('members.archive')"
                    :data-tooltip="activeCount <= 1 ? t('errors.last_active_member') : t('members.archive')"
                    :aria-disabled="activeCount <= 1 ? 'true' : undefined"
                    @click="activeCount <= 1 || patch(m, { archived: true })"
                  >📥</button>
                  <button
                    v-else
                    type="button"
                    class="icon-button"
                    :aria-label="t('members.unarchive')"
                    :data-tooltip="t('members.unarchive')"
                    @click="patch(m, { archived: false })"
                  >📤</button>
                  <button
                    v-if="m.archived_at"
                    type="button"
                    class="icon-button"
                    :aria-label="t('common.delete')"
                    :data-tooltip="t('common.delete')"
                    @click="toDelete = m"
                  >🗑️</button>
                  <button
                    type="button"
                    class="icon-button"
                    :aria-label="t(m.family_member ? 'members.removeFromFamily' : 'members.addToFamily')"
                    :data-tooltip="t(m.family_member ? 'members.removeFromFamily' : 'members.addToFamily')"
                    @click="patch(m, { family_member: !m.family_member })"
                  >{{ m.family_member ? '👪➖' : '👪➕' }}</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </component>
      <p class="muted"><small>{{ t('members.archiveHint') }}</small></p>
      <ConfirmDialog
        :open="toDelete !== null"
        :title="t('members.deleteTitle')"
        :message="t('members.deleteMessage', { name: toDelete?.name ?? '' })"
        :confirm-label="t('common.delete')"
        :busy="deleting"
        @cancel="toDelete = null"
        @confirm="toDelete && remove(toDelete)"
      />

    </template>

    <!-- Native <dialog>: focus trap and Escape to close come for free. -->
    <dialog ref="addDialog" aria-labelledby="add-player-title">
      <article>
        <header>
          <strong id="add-player-title">{{ t('members.addHeading') }}</strong>
        </header>
        <form id="add-player" class="form-row" novalidate @submit.prevent="addMember">
          <label class="grow">
            {{ t('members.name') }}
            <input
              v-model="newName"
              type="text"
              maxlength="50"
              autocomplete="off"
              autofocus
              :aria-invalid="newError ? 'true' : undefined"
            />
            <small v-if="newError">{{ newError }}</small>
          </label>
          <label>
            {{ t('members.color') }}
            <input v-model="newColor" type="color" />
          </label>
          <!-- Full row: the checkbox goes under the name and colour. -->
          <label style="flex-basis: 100%">
            <input v-model="newFamily" type="checkbox" />
            {{ t('members.familyMember') }}
          </label>
        </form>
        <footer class="actions">
          <button type="button" class="secondary" :disabled="adding" @click="addDialog?.close()">{{ t('common.cancel') }}</button>
          <button type="submit" form="add-player" :aria-busy="adding" :disabled="adding">{{ t('common.add') }}</button>
        </footer>
      </article>
    </dialog>
  </section>

</template>
