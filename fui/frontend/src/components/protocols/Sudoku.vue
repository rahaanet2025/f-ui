<template>
  <v-card>
    <v-card-subtitle>Sudoku</v-card-subtitle>
    <v-row>
      <v-col
        cols="12"
        md="8"
      >
        <v-text-field
          v-model="data.key"
          :label="$t('fui.sudoku.key')"
          hide-details
          append-inner-icon="mdi-refresh"
          @click:append-inner="data.key = RandomUtil.randomSeq(32)"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="data.aead_method"
          hide-details
          :label="$t('fui.sudoku.aead')"
          :items="['chacha20-poly1305', 'aes-128-gcm', 'none']"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-select
          v-model="data.table_type"
          hide-details
          :label="$t('fui.sudoku.table')"
          :items="tables"
        />
      </v-col>
      <v-col
        v-if="usesEntropy"
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="layouts"
          :label="$t('fui.sudoku.layouts')"
          placeholder="xpxvvpvv"
          :error-messages="layoutError"
          append-inner-icon="mdi-dice-multiple"
          persistent-hint
          :hint="$t('fui.sudoku.layoutsHint')"
          @click:append-inner="newLayout"
        />
      </v-col>
      <v-col
        cols="6"
        sm="3"
        md="4"
      >
        <v-text-field
          v-model.number="paddingMin"
          type="number"
          min="0"
          max="100"
          :label="$t('fui.sudoku.paddingMin')"
          suffix="%"
          hide-details
        />
      </v-col>
      <v-col
        cols="6"
        sm="3"
        md="4"
      >
        <v-text-field
          v-model.number="paddingMax"
          type="number"
          min="0"
          max="100"
          :label="$t('fui.sudoku.paddingMax')"
          suffix="%"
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
        <v-switch
          v-model="httpMask"
          color="primary"
          :label="$t('fui.sudoku.httpMask')"
          hide-details
        />
      </v-col>
      <template v-if="httpMask">
        <v-col
          cols="12"
          sm="6"
          md="4"
        >
          <v-select
            v-model="data.http_mask_mode"
            hide-details
            :label="$t('fui.sudoku.httpMaskMode')"
            :items="['legacy', 'stream', 'poll', 'ws', 'auto']"
          />
        </v-col>
        <v-col
          cols="12"
          sm="6"
          md="4"
        >
          <v-text-field
            v-model="data.path_root"
            :label="$t('fui.sudoku.pathRoot')"
            hide-details
            clearable
            @click:clear="delete data.path_root"
          />
        </v-col>
      </template>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.fallback"
          :label="$t('fui.sudoku.fallback')"
          placeholder="127.0.0.1:80"
          hide-details
          clearable
          @click:clear="delete data.fallback"
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-switch
          v-model="pureDownlink"
          color="primary"
          :label="$t('fui.sudoku.pureDownlink')"
          hide-details
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12">
        <div class="fui-help">
          {{ $t('fui.sudoku.help') }}
        </div>
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import RandomUtil from '@/plugins/randomUtil'
import type { Inbound, Sudoku } from '@/types/inbounds'

const props = defineProps<{ data: Inbound }>()
// The modal passes the inbound union; this form only ever gets a Sudoku.
const data = computed(() => props.data as unknown as Sudoku)

const tables = [
  { title: 'ASCII (looks like text)', value: 'prefer_ascii' },
  { title: 'Entropy (looks random)', value: 'prefer_entropy' },
  { title: 'Up ASCII, down entropy', value: 'up_ascii_down_entropy' },
  { title: 'Up entropy, down ASCII', value: 'up_entropy_down_ascii' },
]

// Custom byte layouts apply to the directions that use the entropy table.
// Each is 8 symbols: 2 x, 2 p and 4 v. Several are tried in turn (rotation);
// the server also accepts the default layout, so clients can move over
// gradually. The JSON subscription gives clients the same list.
const usesEntropy = computed(() => (data.value.table_type ?? 'prefer_ascii').includes('entropy'))

function layoutOk(p: string) {
  if (!/^[xpv]{8}$/.test(p)) return false
  const count = (c: string) => p.split(c).length - 1
  return count('x') == 2 && count('p') == 2 && count('v') == 4
}

const layouts = computed({
  get: () => (data.value.custom_tables?.length ? data.value.custom_tables : data.value.custom_table ? [data.value.custom_table] : []).join(', '),
  set: (v: string) => {
    const list = (v ?? '').toLowerCase().split(/[\s,]+/).filter(p => p.length > 0)
    delete data.value.custom_table
    delete data.value.custom_tables
    if (list.length == 1) data.value.custom_table = list[0]
    else if (list.length > 1) data.value.custom_tables = list
  },
})

const layoutError = computed(() =>
  layouts.value.split(/[\s,]+/).filter(p => p.length > 0).every(layoutOk) ? '' : 'xpxvvpvv: 2 × x, 2 × p, 4 × v')

function newLayout() {
  const symbols = ['x', 'x', 'p', 'p', 'v', 'v', 'v', 'v']
  for (let i = symbols.length - 1; i > 0; i--) {
    const j = RandomUtil.randomInt(i + 1)
    ;[symbols[i], symbols[j]] = [symbols[j], symbols[i]]
  }
  const current = layouts.value ? layouts.value + ', ' : ''
  layouts.value = current + symbols.join('')
}

const paddingMin = computed({
  get: () => data.value.padding_min ?? 10,
  set: (v: number) => { data.value.padding_min = Number.isFinite(v) ? v : undefined },
})
const paddingMax = computed({
  get: () => data.value.padding_max ?? 30,
  set: (v: number) => { data.value.padding_max = Number.isFinite(v) ? v : undefined },
})
const pureDownlink = computed({
  get: () => data.value.enable_pure_downlink ?? true,
  set: (v: boolean) => { data.value.enable_pure_downlink = v },
})
const httpMask = computed({
  get: () => !data.value.disable_http_mask,
  set: (v: boolean) => {
    if (v) delete data.value.disable_http_mask
    else {
      data.value.disable_http_mask = true
      delete data.value.http_mask_mode
      delete data.value.path_root
    }
  },
})
</script>
