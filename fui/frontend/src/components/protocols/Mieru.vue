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
    <v-expansion-panels
      variant="accordion"
      class="mt-2"
    >
      <v-expansion-panel :title="$t('fui.mieru.tp.title')">
        <v-expansion-panel-text>
          <v-row>
            <v-col
              cols="12"
              sm="6"
              md="4"
            >
              <v-select
                v-model="lowMode"
                hide-details
                :label="$t('fui.mieru.tp.lowEntropy')"
                :items="lowModes"
              />
            </v-col>
            <v-col
              v-if="lowMode"
              cols="12"
              sm="6"
              md="4"
            >
              <v-select
                v-model="lowRotation"
                hide-details
                :label="$t('fui.mieru.tp.rotation')"
                :items="rotations"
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
                v-model="nonceType"
                hide-details
                :label="$t('fui.mieru.tp.nonce')"
                :items="nonceTypes"
              />
            </v-col>
            <template v-if="nonceType && nonceType !== 'NONCE_TYPE_RANDOM'">
              <v-col
                cols="6"
                sm="3"
                md="2"
              >
                <v-text-field
                  v-model.number="nonceMin"
                  type="number"
                  min="0"
                  max="12"
                  hide-details
                  :label="$t('fui.mieru.tp.nonceMin')"
                />
              </v-col>
              <v-col
                cols="6"
                sm="3"
                md="2"
              >
                <v-text-field
                  v-model.number="nonceMax"
                  type="number"
                  min="0"
                  max="12"
                  hide-details
                  :label="$t('fui.mieru.tp.nonceMax')"
                />
              </v-col>
            </template>
          </v-row>
          <v-row>
            <v-col
              cols="6"
              sm="3"
            >
              <v-text-field
                v-model.number="padMiddle"
                type="number"
                min="0"
                max="255"
                hide-details
                :label="$t('fui.mieru.tp.padMiddle')"
              />
            </v-col>
            <v-col
              cols="6"
              sm="3"
            >
              <v-text-field
                v-model.number="padEnd"
                type="number"
                min="0"
                max="255"
                hide-details
                :label="$t('fui.mieru.tp.padEnd')"
              />
            </v-col>
            <v-col
              cols="6"
              sm="3"
            >
              <v-switch
                v-model="fragment"
                color="primary"
                hide-details
                :label="$t('fui.mieru.tp.fragment')"
              />
            </v-col>
            <v-col
              v-if="fragment"
              cols="6"
              sm="3"
            >
              <v-text-field
                v-model.number="fragmentSleep"
                type="number"
                min="0"
                max="100"
                hide-details
                :label="$t('fui.mieru.tp.fragmentSleep')"
              />
            </v-col>
          </v-row>
          <v-row>
            <v-col
              cols="6"
              sm="3"
            >
              <v-text-field
                v-model.number="seed"
                type="number"
                hide-details
                :label="$t('fui.mieru.tp.seed')"
              />
            </v-col>
            <v-col
              cols="6"
              sm="5"
            >
              <v-switch
                v-model="unlockAll"
                color="primary"
                hide-details
                :label="$t('fui.mieru.tp.unlockAll')"
              />
            </v-col>
          </v-row>
          <v-row>
            <v-col cols="12">
              <div class="fui-help">
                {{ $t('fui.mieru.tp.help') }}
              </div>
            </v-col>
          </v-row>
        </v-expansion-panel-text>
      </v-expansion-panel>
    </v-expansion-panels>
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

// The traffic pattern is kept in mieru's own JSON (its field names and enum
// strings). A field left empty is left out, so mieru chooses it; an empty
// pattern is no pattern at all.
type Group = 'lowEntropy' | 'nonce' | 'padding' | 'tcpFragment' | null
type Value = string | number | boolean

function read(group: Group, key: string): Value | undefined {
  const tp = data.value.trafficPattern as Record<string, unknown> | undefined
  if (!tp) return undefined
  const holder = group ? tp[group] as Record<string, unknown> | undefined : tp
  return holder?.[key] as Value | undefined
}

function write(group: Group, key: string, value: Value | undefined) {
  const tp = (data.value.trafficPattern ?? {}) as Record<string, unknown>
  const holder = group ? (tp[group] ?? {}) as Record<string, unknown> : tp
  if (value === undefined || value === '' || value === false) delete holder[key]
  else holder[key] = value
  if (group) {
    if (Object.keys(holder).length) tp[group] = holder
    else delete tp[group]
  }
  if (Object.keys(tp).length) data.value.trafficPattern = tp
  else delete data.value.trafficPattern
}

function text(group: Group, key: string) {
  return computed({
    get: () => (read(group, key) as string | undefined) ?? '',
    set: (v: string) => write(group, key, v || undefined),
  })
}

function number(group: Group, key: string, min: number, max: number) {
  return computed({
    get: () => read(group, key) as number | undefined,
    set: (v: number | string | undefined | null) => {
      const n = Number(v)
      if (v === '' || v === undefined || v === null || !Number.isInteger(n)) write(group, key, undefined)
      else write(group, key, Math.min(max, Math.max(min, n)))
    },
  })
}

function flag(group: Group, key: string) {
  return computed({
    get: () => read(group, key) === true,
    set: (v: boolean) => write(group, key, v),
  })
}

const lowMode = text('lowEntropy', 'mode')
const lowRotation = text('lowEntropy', 'maskRotation')
const nonceType = text('nonce', 'type')
const nonceMin = number('nonce', 'minLen', 0, 12)
const nonceMax = number('nonce', 'maxLen', 0, 12)
const padMiddle = number('padding', 'maxMiddlePaddingLen', 0, 255)
const padEnd = number('padding', 'maxEndPaddingLen', 0, 255)
const fragment = flag('tcpFragment', 'enable')
const fragmentSleep = number('tcpFragment', 'maxSleepMs', 0, 100)
const seed = number(null, 'seed', 0, 2147483647)
const unlockAll = flag(null, 'unlockAll')

const lowModes = computed(() => [
  { title: i18n.global.t('fui.default'), value: '' },
  { title: i18n.global.t('fui.mieru.tp.off'), value: 'LOW_ENTROPY_MODE_OFF' },
  { title: '56 / 64 (+15%)', value: 'LOW_ENTROPY_MODE_56' },
  { title: '48 / 64 (+34%)', value: 'LOW_ENTROPY_MODE_48' },
  { title: '40 / 64 (+60%)', value: 'LOW_ENTROPY_MODE_40' },
  { title: '32 / 64 (+100%)', value: 'LOW_ENTROPY_MODE_32' },
])

const rotations = computed(() => {
  const items = [
    { title: i18n.global.t('fui.default'), value: '' },
    { title: i18n.global.t('fui.mieru.tp.noRotation'), value: 'LOW_ENTROPY_MASK_NO_ROTATION' },
  ]
  for (let i = 1; i <= 15; i++) items.push({ title: '→ ' + i, value: 'LOW_ENTROPY_MASK_ROTATE_RIGHT_' + i })
  for (let i = 1; i <= 15; i++) items.push({ title: '← ' + i, value: 'LOW_ENTROPY_MASK_ROTATE_LEFT_' + i })
  return items
})

const nonceTypes = computed(() => [
  { title: i18n.global.t('fui.default'), value: '' },
  { title: i18n.global.t('fui.mieru.tp.nonceRandom'), value: 'NONCE_TYPE_RANDOM' },
  { title: i18n.global.t('fui.mieru.tp.noncePrintable'), value: 'NONCE_TYPE_PRINTABLE' },
  { title: i18n.global.t('fui.mieru.tp.nonceSubset'), value: 'NONCE_TYPE_PRINTABLE_SUBSET' },
])
</script>
