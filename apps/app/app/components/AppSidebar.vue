<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { accountPath, settingsPath } from '#ui/account-page'
import { product } from '../../shared/product'

import {
  ArrowLeftRight,
  ChartColumn,
  Landmark,
  House,
  ListFilter,
  MessageCircleQuestion,
  PiggyBank,
  Repeat,
  Scale,
  Tags,
  Target,
  TrendingUp,
  Users,
  Wallet,
  FolderOpen,
  ReceiptText,
} from '@lucide/vue'
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
function entry(item: { to: string; icon: typeof House; labelKey: string }) {
  return {
    id: item.to,
    to: localePath(item.to),
    label: t(item.labelKey),
    icon: item.icon,
    active: active(item.to),
  }
}
const groups = computed(() => [
  { id: 'start', entries: [{ to: '/', icon: House, labelKey: 'nav.overview' }].map(entry) },
  {
    id: 'money',
    label: t('nav.money'),
    entries: [
      { to: '/accounts', icon: Wallet, labelKey: 'nav.accounts' },
      { to: '/transactions', icon: ArrowLeftRight, labelKey: 'nav.transactions' },
      { to: '/contracts', icon: Repeat, labelKey: 'nav.contracts' },
    ].map(entry),
  },
  {
    id: 'analysis',
    label: t('nav.analysis'),
    entries: [
      { to: '/statistics', icon: ChartColumn, labelKey: 'nav.statistics' },
      { to: '/net-worth', icon: Scale, labelKey: 'nav.netWorth' },
      { to: '/forecast', icon: TrendingUp, labelKey: 'nav.forecast' },
      { to: '/questions', icon: MessageCircleQuestion, labelKey: 'nav.questions' },
    ].map(entry),
  },
  {
    id: 'planning',
    label: t('nav.planning'),
    entries: [
      { to: '/budgets', icon: PiggyBank, labelKey: 'nav.budgets' },
      { to: '/goals', icon: Target, labelKey: 'nav.goals' },
      { to: '/projects', icon: FolderOpen, labelKey: 'nav.projects' },
      { to: '/taxes', icon: ReceiptText, labelKey: 'nav.taxes' },
    ].map(entry),
  },
  {
    id: 'setup',
    label: t('nav.setup'),
    entries: [
      { to: '/household', icon: Users, labelKey: 'nav.household' },
      { to: '/categories', icon: Tags, labelKey: 'nav.categories' },
      { to: '/rules', icon: ListFilter, labelKey: 'nav.rules' },
      { to: '/connections', icon: Landmark, labelKey: 'nav.bankAccess' },
    ].map(entry),
  },
])
// The page of one account belongs to the accounts, the list behind a figure to the statistics, a
// conversation to the questions and the page of one project to the projects.
function active(path: string): boolean {
  const here = route.path.replace(/\/$/, '')
  const target = localePath(path).replace(/\/$/, '')
  if (path !== '/') {
    if (path === '/transactions' && here === localePath('/sorting')) return true
    const nested =
      path === '/transactions' ||
      path === '/accounts' ||
      path === '/statistics' ||
      path === '/questions' ||
      path === '/projects'
    return here === target || (nested && here.startsWith(`${target}/`))
  }
  const start = localePath('/').replace(/\/$/, '')
  return here === start
}
const session = useSessionStore()
const notify = useNotify()
const name = computed(() => session.me?.name || session.me?.email || '')

async function signOut() {
  try {
    await session.signOut()
    await navigateTo(localePath('/sign-in'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiSidebar collapsible="offcanvas" role="complementary" :aria-label="t('nav.sidebar')">
    <UiSidebarHeader>
      <div class="flex items-center gap-2 px-2 py-1.5">
        <BrandMark />
        <span class="text-base font-semibold">{{ product }}</span>
      </div>
    </UiSidebarHeader>
    <UiSidebarContent class="md:[&_[data-sidebar=menu-button]]:h-8 md:[&_[data-sidebar=menu-button]]:py-1">
      <CustomSidebarNavigation :label="t('nav.label')" :groups="groups" />
    </UiSidebarContent>
    <UiSidebarFooter>
      <div class="px-2">
        <LegalLinks />
      </div>
      <CustomUserMenu
        v-if="session.me"
        variant="sidebar"
        :account-id="session.me.id"
        :name="name"
        :picture-url="session.pictureUrl"
        :account-navigation="{
          accountTo: localePath(accountPath),
          settingsTo: localePath(settingsPath),
          label: t('settings.account.title'),
        }"
        :labels="{
          menu: t('userMenu.label'),
          language: t('preferences.language'),
          theme: t('preferences.theme'),
          light: t('theme.light'),
          dark: t('theme.dark'),
          system: t('theme.system'),
          settings: t('nav.settings'),
          signOut: t('userMenu.signOut'),
        }"
        @sign-out="signOut"
      />
    </UiSidebarFooter>
    <CustomSidebarRail :label="t('nav.toggle')" />
  </UiSidebar>
</template>
