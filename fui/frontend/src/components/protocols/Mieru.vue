<template>
  <v-card>
    <v-card-subtitle>mieru</v-card-subtitle>
    <v-row>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="data.protocol"
          hide-details
          :label="$t('fui.mieru.transport')"
          :items="['TCP', 'UDP']"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.port_range"
          :label="$t('fui.mieru.portRange')"
          placeholder="20000-20100"
          hide-details
          clearable
          @click:clear="delete data.port_range"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="data.multiplexing"
          hide-details
          :label="$t('fui.mieru.multiplexing')"
          :items="multiplexing"
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12">
        <div class="fui-help">
          {{ $t('fui.mieru.help') }}
        </div>
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { i18n } from '@/locales'
import type { Inbound, Mieru } from '@/types/inbounds'

const props = defineProps<{ data: Inbound }>()
// The modal passes the inbound union; this form only ever gets a Mieru.
const data = computed(() => props.data as unknown as Mieru)

const multiplexing = computed(() => [
  { title: i18n.global.t('fui.default'), value: '' },
  { title: 'LOW', value: 'LOW' },
  { title: 'MIDDLE', value: 'MIDDLE' },
  { title: 'HIGH', value: 'HIGH' },
])

if (data.value.multiplexing === undefined) data.value.multiplexing = ''
</script>
