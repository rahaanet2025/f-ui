<template>
  <v-card>
    <v-card-subtitle>{{ isSoar ? 'Soar' : 'CottenDNS' }}</v-card-subtitle>
    <v-row>
      <v-col
        v-if="isSoar"
        cols="12"
        md="6"
      >
        <v-text-field
          v-model="soar.domain"
          :label="$t('fui.dns.domain')"
          placeholder="s.example.com"
          hide-details
        />
      </v-col>
      <v-col
        v-else
        cols="12"
        md="6"
      >
        <v-combobox
          v-model="cotten.domains"
          :label="$t('fui.dns.domains')"
          placeholder="c.example.com"
          multiple
          chips
          closable-chips
          hide-details
        />
      </v-col>
      <v-col
        v-if="isSoar"
        cols="12"
        md="6"
      >
        <v-text-field
          v-model="soar.private_key"
          :label="$t('fui.dns.privateKey')"
          hide-details
          append-inner-icon="mdi-refresh"
          @click:append-inner="newSoarKey"
          @update:model-value="loadPublicKey"
        />
      </v-col>
      <v-col
        v-else
        cols="12"
        md="6"
      >
        <v-text-field
          v-model="cotten.key"
          :label="$t('fui.dns.key')"
          hide-details
          append-inner-icon="mdi-refresh"
          :error="cotten.key.length > 0 && cotten.key.length < 32"
          @click:append-inner="cotten.key = RandomUtil.randomHex(32)"
        />
      </v-col>
      <v-col
        v-if="isSoar && publicKey"
        cols="12"
      >
        <v-text-field
          :model-value="publicKey"
          :label="$t('fui.dns.publicKey')"
          readonly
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
        <v-text-field
          v-model="data.resolvers"
          :label="$t('fui.dns.resolvers')"
          placeholder="auto"
          hide-details
        />
      </v-col>
      <v-col
        v-if="isSoar"
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="soar.country"
          :label="$t('fui.dns.country')"
          placeholder="ir"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.allow_ports"
          :label="$t('fui.dns.allowPorts')"
          placeholder="any"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model.number="maxSessions"
          type="number"
          min="0"
          :label="$t('fui.dns.maxSessions')"
          hide-details
        />
      </v-col>
      <v-col
        cols="12"
        sm="6"
        md="4"
      >
        <v-text-field
          v-model="data.fallback"
          :label="$t('fui.dns.fallback')"
          placeholder="127.0.0.1:5300"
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
          v-model="data.allow_private"
          color="primary"
          :label="$t('fui.dns.allowPrivate')"
          hide-details
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12">
        <div class="fui-help">
          {{ $t('fui.dns.help', { domain: isSoar ? 's.example.com' : 'c.example.com' }) }}
        </div>
      </v-col>
    </v-row>
  </v-card>
</template>

<script setup lang="ts">
import { computed, ref, onMounted } from 'vue'
import RandomUtil from '@/plugins/randomUtil'
import HttpUtils from '@/plugins/httputil'
import { InTypes, type Inbound, type CottenDNS, type Soar } from '@/types/inbounds'

const props = defineProps<{ data: Inbound }>()
// The modal passes the inbound union; this form only gets a DNS tunnel.
const data = computed(() => props.data as unknown as CottenDNS | Soar)

const isSoar = computed(() => data.value.type === InTypes.Soar)
const soar = computed(() => data.value as Soar)
const cotten = computed(() => data.value as CottenDNS)
const publicKey = ref('')


const maxSessions = computed({
  get: () => data.value.max_sessions ?? 0,
  set: (v: number) => {
    if (Number.isFinite(v) && v > 0) data.value.max_sessions = v
    else delete data.value.max_sessions
  },
})

let lookup = 0
async function loadPublicKey() {
  if (!isSoar.value || !soar.value.private_key) {
    publicKey.value = ''
    return
  }
  const id = ++lookup
  const msg = await HttpUtils.get<string[]>('api/keypairs', { k: 'soar-public', o: soar.value.private_key })
  if (id !== lookup) return
  publicKey.value = msg.success && msg.obj.length === 1 && !msg.obj[0].startsWith('Invalid') ? msg.obj[0] : ''
}

async function newSoarKey() {
  const msg = await HttpUtils.get<string[]>('api/keypairs', { k: 'soar' })
  if (msg.success && msg.obj.length === 2) {
    soar.value.private_key = msg.obj[0]
    publicKey.value = msg.obj[1]
  }
}

onMounted(() => {
  if (!isSoar.value && !Array.isArray(cotten.value.domains)) cotten.value.domains = []
  loadPublicKey()
})
</script>
