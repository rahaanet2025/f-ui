<template>
  <v-card
    class="fui-iran"
    :loading="loading"
  >
    <v-card-title class="d-flex align-center">
      {{ $t('fui.iran.title') }}
      <v-spacer />
      <v-btn
        variant="text"
        size="small"
        :loading="updating"
        :disabled="loading"
        @click="update"
      >
        {{ $t('fui.iran.updateNow') }}
      </v-btn>
    </v-card-title>
    <v-card-text>
      <div class="fui-help mb-4">
        {{ $t('fui.iran.help') }}
      </div>
      <v-row>
        <v-col
          cols="12"
          sm="6"
          md="4"
        >
          <v-select
            v-model="domains"
            :items="modes"
            :label="$t('fui.iran.domains')"
            hide-details
          />
        </v-col>
        <v-col
          cols="12"
          sm="6"
          md="4"
        >
          <v-select
            v-model="ips"
            :items="modes"
            :label="$t('fui.iran.ips')"
            hide-details
          />
        </v-col>
        <v-col
          cols="12"
          md="4"
          class="d-flex align-center"
        >
          <v-btn
            color="primary"
            variant="flat"
            :disabled="!changed || loading"
            :loading="saving"
            @click="save"
          >
            {{ $t('actions.save') }}
          </v-btn>
        </v-col>
      </v-row>
      <div class="fui-iran-status mt-4">
        <span
          v-for="f in status.files"
          :key="f.name"
          class="me-4"
        >
          <b>{{ f.name }}</b>:
          {{ f.updated ? sizeOf(f.size) + ' · ' + when(f.updated) : $t('fui.iran.notYet') }}
        </span>
        <span v-if="status.overrides > 0">
          {{ $t('fui.iran.overrides', { n: status.overrides }) }}
        </span>
        <div
          v-if="status.lastError"
          class="text-error mt-1"
        >
          {{ status.lastError }}
        </div>
      </div>
      <div class="fui-help mt-3">
        {{ $t('fui.iran.source') }}
      </div>
    </v-card-text>
  </v-card>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { push } from 'notivue'
import { i18n } from '@/locales'
import HttpUtils from '@/plugins/httputil'

interface IranStatus {
  domains: string
  ips: string
  overrides: number
  files: { name: string, size: number, updated: number }[]
  lastRun: number
  lastError: string
}

const loading = ref(false)
const saving = ref(false)
const updating = ref(false)
const status = ref<IranStatus>({ domains: 'none', ips: 'none', overrides: 0, files: [], lastRun: 0, lastError: '' })
const domains = ref('none')
const ips = ref('none')

const modes = computed(() => [
  { title: i18n.global.t('fui.iran.none'), value: 'none' },
  { title: i18n.global.t('fui.iran.direct'), value: 'direct' },
  { title: i18n.global.t('fui.iran.block'), value: 'block' },
])

const changed = computed(() => domains.value !== status.value.domains || ips.value !== status.value.ips)

const setStatus = (s: IranStatus) => {
  status.value = s
  domains.value = s.domains
  ips.value = s.ips
}

const load = async () => {
  loading.value = true
  const msg = await HttpUtils.get<IranStatus>('api/fuiIran')
  if (msg.success && msg.obj) setStatus(msg.obj)
  loading.value = false
}

const save = async () => {
  saving.value = true
  const data = { fuiIranDomains: domains.value, fuiIranIps: ips.value }
  const msg = await HttpUtils.post('api/save', { object: 'settings', action: 'set', data: JSON.stringify(data) })
  saving.value = false
  if (msg.success) {
    push.success({ title: i18n.global.t('success'), duration: 4000, message: i18n.global.t('fui.iran.saved') })
    // The lists are fetched in the background on first use.
    setTimeout(load, 4000)
    await load()
  }
}

const update = async () => {
  updating.value = true
  const msg = await HttpUtils.post<IranStatus>('api/fuiIranUpdate', {})
  updating.value = false
  if (msg.success && msg.obj) setStatus(msg.obj)
}

const sizeOf = (n: number) => n >= 1048576 ? (n / 1048576).toFixed(1) + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'
const when = (t: number) => new Date(t * 1000).toLocaleString(i18n.global.locale.value === 'fa' ? 'fa-IR' : undefined)

onMounted(load)
</script>

<style scoped>
.fui-iran-status { font-size: 13px; color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity)); }
</style>
