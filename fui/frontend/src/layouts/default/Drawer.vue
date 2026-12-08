<template>
  <v-navigation-drawer
    v-model="showDrawer"
    class="fui-side"
    :temporary="isMobile"
    :permanent="!isMobile"
    width="244"
    floating
    @click="isMobile ? $emit('toggleDrawer') : null"
  >
    <div class="fui-brand">
      <span class="fui-appicon">
        <svg
          viewBox="0 0 24 24"
          aria-hidden="true"
        >
          <path
            d="M7 4.5h10.5M7 4.5v15M7 11.5h8"
            fill="none"
            stroke="currentColor"
            stroke-width="2.4"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </span>
      <div style="min-width:0;flex:1">
        <b>F-UI</b>
        <small>{{ $t('fui.tagline') }}</small>
      </div>
      <v-icon
        v-if="isMobile"
        icon="mdi-close"
        size="18"
      />
    </div>

    <template
      v-for="group in groups"
      :key="group.title"
    >
      <div class="fui-sh">
        {{ $t(group.title) }}
      </div>
      <v-list
        density="compact"
        nav
      >
        <v-list-item
          v-for="item in group.items"
          :key="item.title"
          class="fui-si"
          link
          :to="item.path"
          :active="router.currentRoute.value.path == item.path"
          :prepend-icon="item.icon"
          :title="$t(item.title)"
        />
      </v-list>
    </template>

    <template #append>
      <div class="fui-sidefoot">
        <v-list
          density="compact"
          nav
          style="margin: 0 -4px 8px"
        >
          <v-list-item
            class="fui-si"
            prepend-icon="mdi-logout"
            :title="$t('menu.logout')"
            @click="Logout"
          />
        </v-list>
        <div style="display:flex;justify-content:space-between;align-items:center">
          <span><i class="fui-dot" />F-UI {{ version }}</span>
          <a
            href="https://github.com/alireza0/s-ui"
            target="_blank"
            rel="noopener"
          >{{ $t('fui.basedOn') }}</a>
        </div>
      </div>
    </template>
  </v-navigation-drawer>
</template>

<script lang="ts" setup>
import { computed } from 'vue'
import router from '@/router'
import { logout } from '@/plugins/httputil'
import Data from '@/store/modules/data'

const props = defineProps<{ isMobile: boolean, displayDrawer: boolean }>()
defineEmits<{ toggleDrawer: [] }>()

const showDrawer = computed((): boolean => {
  return props.displayDrawer
})

const version = computed(() => Data().version)

const groups = [
  {
    title: 'fui.nav.proxy',
    items: [
      { title: 'pages.home', icon: 'mdi-view-dashboard-outline', path: '/' },
      { title: 'pages.inbounds', icon: 'mdi-download-network-outline', path: '/inbounds' },
      { title: 'pages.clients', icon: 'mdi-account-multiple-outline', path: '/clients' },
      { title: 'pages.outbounds', icon: 'mdi-upload-network-outline', path: '/outbounds' },
      { title: 'pages.endpoints', icon: 'mdi-lan-connect', path: '/endpoints' },
      { title: 'pages.services', icon: 'mdi-server-outline', path: '/services' },
    ],
  },
  {
    title: 'fui.nav.routing',
    items: [
      { title: 'pages.tls', icon: 'mdi-certificate-outline', path: '/tls' },
      { title: 'pages.basics', icon: 'mdi-tune-variant', path: '/basics' },
      { title: 'pages.rules', icon: 'mdi-call-split', path: '/rules' },
      { title: 'pages.dns', icon: 'mdi-dns-outline', path: '/dns' },
    ],
  },
  {
    title: 'fui.nav.panel',
    items: [
      { title: 'pages.admins', icon: 'mdi-shield-account-outline', path: '/admins' },
      { title: 'pages.settings', icon: 'mdi-cog-outline', path: '/settings' },
    ],
  },
]

const Logout = async () => {
  logout()
}
</script>
