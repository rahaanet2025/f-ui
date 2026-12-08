<template>
  <v-card>
    <v-card-subtitle>{{ $t('fui.mtproto.title') }}</v-card-subtitle>
    <v-row>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model.trim="data.domain"
          :label="$t('fui.mtproto.domain')"
          placeholder="www.example.com"
          :error="!data.domain"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model.trim="data.fronting_host"
          :label="$t('fui.mtproto.frontingHost')"
          :placeholder="data.domain || '127.0.0.1'"
          hide-details
          clearable
          @click:clear="delete data.fronting_host"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model.number="frontingPort"
          type="number"
          min="1"
          max="65535"
          :label="$t('fui.mtproto.frontingPort')"
          placeholder="443"
          hide-details
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="preferIp"
          hide-details
          :label="$t('fui.mtproto.preferIp')"
          :items="preferIpItems"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-switch
          v-model="drs"
          :label="$t('fui.mtproto.drs')"
          hide-details
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12">
        <v-combobox
          v-model="urls"
          :label="$t('fui.mtproto.doppelganger')"
          :placeholder="data.domain ? 'https://' + data.domain + '/' : ''"
          multiple
          chips
          closable-chips
          hide-details
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12">
        <div class="fui-help">
          {{ $t('fui.mtproto.help') }}
        </div>
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { i18n } from '@/locales'
import type { Inbound, MTProto } from '@/types/inbounds'

const props = defineProps<{ data: Inbound }>()
// The modal passes the inbound union; this form only ever gets an MTProto.
const data = computed(() => props.data as unknown as MTProto)

const preferIpItems = computed(() => [
  { title: i18n.global.t('fui.mtproto.ipv4First'), value: 'prefer-ipv4' },
  { title: i18n.global.t('fui.mtproto.ipv6First'), value: 'prefer-ipv6' },
  { title: i18n.global.t('fui.mtproto.ipv4Only'), value: 'only-ipv4' },
  { title: i18n.global.t('fui.mtproto.ipv6Only'), value: 'only-ipv6' },
])

const preferIp = computed({
  get: () => data.value.prefer_ip || 'prefer-ipv4',
  set: (v: string) => {
    if (v === 'prefer-ipv4') delete data.value.prefer_ip
    else data.value.prefer_ip = v
  },
})

const frontingPort = computed({
  get: () => data.value.fronting_port,
  set: (v: number | string | undefined) => {
    const n = Number(v)
    if (!v || !Number.isInteger(n) || n < 1 || n > 65535) delete data.value.fronting_port
    else data.value.fronting_port = n
  },
})

const drs = computed({
  get: () => !data.value.disable_drs,
  set: (v: boolean) => {
    if (v) delete data.value.disable_drs
    else data.value.disable_drs = true
  },
})

const urls = computed({
  get: () => data.value.doppelganger_urls ?? [],
  set: (v: string[]) => {
    const list = v.map(u => u.trim()).filter(u => /^https:\/\/\S+$/.test(u))
    if (list.length) data.value.doppelganger_urls = list
    else delete data.value.doppelganger_urls
  },
})
</script>
