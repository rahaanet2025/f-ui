<template>
  <v-card>
    <v-card-subtitle>TrustTunnel</v-card-subtitle>
    <v-row>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="network"
          hide-details
          :label="$t('fui.trusttunnel.network')"
          :items="networkItems"
        />
      </v-col>
      <v-col
        v-if="network === ''"
        cols="12"
        sm="6"
        md="4"
      >
        <v-switch
          v-model="clientHttp3"
          color="primary"
          :label="$t('fui.trusttunnel.clientHttp3')"
          hide-details
        />
      </v-col>
      <v-col
        v-if="network !== 'tcp'"
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="congestion"
          hide-details
          :label="$t('fui.trusttunnel.congestion')"
          :items="congestionItems"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-switch
          v-model="antiDpi"
          color="primary"
          :label="$t('fui.trusttunnel.antiDpi')"
          hide-details
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12">
        <div class="fui-help">
          {{ $t('fui.trusttunnel.help') }}
        </div>
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { i18n } from '@/locales'
import type { Inbound, TrustTunnel } from '@/types/inbounds'

const props = defineProps<{ data: Inbound }>()
// The modal passes the inbound union; this form only ever gets a TrustTunnel.
const data = computed(() => props.data as unknown as TrustTunnel)

const networkItems = computed(() => [
  { title: i18n.global.t('fui.trusttunnel.both'), value: '' },
  { title: i18n.global.t('fui.trusttunnel.tcpOnly'), value: 'tcp' },
  { title: i18n.global.t('fui.trusttunnel.udpOnly'), value: 'udp' },
])

const congestionItems = computed(() => [
  { title: 'BBR (' + i18n.global.t('fui.default') + ')', value: '' },
  { title: 'Cubic', value: 'cubic' },
  { title: 'Reno', value: 'reno' },
])

// Empty values are left out of the saved inbound, so the core uses its
// defaults and old inbounds stay as they were.
const network = computed({
  get: () => data.value.network || '',
  set: (v: string) => {
    if (v) data.value.network = v as 'tcp' | 'udp'
    else delete data.value.network
    if (v) delete data.value.client_http3
    if (v === 'tcp') delete data.value.quic_congestion_control
  },
})

const clientHttp3 = computed({
  get: () => !!data.value.client_http3,
  set: (v: boolean) => {
    if (v) data.value.client_http3 = true
    else delete data.value.client_http3
  },
})

const congestion = computed({
  get: () => data.value.quic_congestion_control || '',
  set: (v: string) => {
    if (v) data.value.quic_congestion_control = v
    else delete data.value.quic_congestion_control
  },
})

const antiDpi = computed({
  get: () => !!data.value.client_anti_dpi,
  set: (v: boolean) => {
    if (v) data.value.client_anti_dpi = true
    else delete data.value.client_anti_dpi
  },
})
</script>
