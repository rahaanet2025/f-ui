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
