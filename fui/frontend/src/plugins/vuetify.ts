/**
 * plugins/vuetify.ts
 *
 * F-UI theme: a "mineral matte" look -- quiet grey-green
 * surfaces, one muted accent, hairline borders instead of shadows.
 */

// Styles
import '@mdi/font/css/materialdesignicons.css'
import 'vuetify/styles/main.css'
import '@/styles/fui.css'

import { fa, en, vi, zhHans, zhHant, ru } from 'vuetify/locale'

// Composables
import { createVuetify } from 'vuetify'

// Accent colours: [light, dark]
export const accents: Record<string, [string, string]> = {
  slate: ['#4C7A8C', '#7FA6B5'],
  sage: ['#667F63', '#97B293'],
  clay: ['#9C6B54', '#C79C86'],
  plum: ['#7A6690', '#AA97BD'],
  graphite: ['#55595E', '#AEB2B6'],
}

export function savedAccent(): string {
  try {
    const a = localStorage.getItem('fui-accent') ?? 'slate'
    return a in accents ? a : 'slate'
  } catch {
    return 'slate'
  }
}

const [accentLight, accentDark] = accents[savedAccent()]

export default createVuetify({
  defaults: {
    global: { ripple: false },
    VRow: { density: 'compact' },
    VTextField: { variant: 'outlined', density: 'compact', color: 'primary' },
    VSelect: { variant: 'outlined', density: 'compact', color: 'primary' },
    VCombobox: { variant: 'outlined', density: 'compact', color: 'primary' },
    VAutocomplete: { variant: 'outlined', density: 'compact', color: 'primary' },
    VTextarea: { variant: 'outlined', density: 'compact', color: 'primary' },
    VCard: { flat: true, rounded: 'lg' },
    VBtn: { rounded: 'md' },
    VChip: { rounded: 'lg' },
    VSwitch: { color: 'primary', inset: true, density: 'compact' },
    VCheckbox: { color: 'primary', density: 'compact' },
    VTabs: { color: 'primary' },
    VDialog: { scrim: 'rgba(20, 22, 24, 0.45)' },
    VTooltip: { location: 'top' },
  },
  theme: {
    defaultTheme: localStorage.getItem('theme') ?? 'system',
    themes: {
      light: {
        dark: false,
        colors: {
          background: '#F1F2EF',
          surface: '#FAFAF8',
          'surface-bright': '#FFFFFF',
          'surface-variant': '#E4E7E3',
          'on-surface-variant': '#62676D',
          'on-background': '#202326',
          'on-surface': '#202326',
          primary: accentLight,
          'on-primary': '#FFFFFF',
          secondary: '#62676D',
          success: '#6F9273',
          warning: '#B98F45',
          error: '#B1625B',
          info: '#5C7FA0',
        },
        variables: {
          'border-color': '#202326',
          'border-opacity': 0.09,
          'medium-emphasis-opacity': 0.66,
          'hover-opacity': 0.05,
          'activated-opacity': 0.13,
        },
      },
      dark: {
        dark: true,
        colors: {
          background: '#1F2124',
          surface: '#26292C',
          'surface-bright': '#2F3236',
          'surface-variant': '#2A2D31',
          'on-surface-variant': '#A0A5AA',
          'on-background': '#E6E7E4',
          'on-surface': '#E6E7E4',
          primary: accentDark,
          'on-primary': '#15191B',
          secondary: '#A0A5AA',
          success: '#8DB092',
          warning: '#CFAA66',
          error: '#CC847C',
          info: '#86A6C4',
        },
        variables: {
          'border-color': '#FFFFFF',
          'border-opacity': 0.075,
          'medium-emphasis-opacity': 0.68,
          'hover-opacity': 0.06,
          'activated-opacity': 0.14,
        },
      },
    },
  },
  locale: {
    locale: localStorage.getItem("locale") ?? 'en',
    fallback: 'en',
    messages: { en, fa, vi, zhHans, zhHant, ru },
  },
})
