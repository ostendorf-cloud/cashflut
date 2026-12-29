<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import {
  ArrowLeftRight,
  ListChecks,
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
import { useSidebar } from '#ui/components/ui/sidebar'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const { setOpenMobile } = useSidebar()

// On a phone the sidebar lies over the page. It closes when the person picks a page.
watch(
  () => route.path,
  () => setOpenMobile(false),
)

const items = [
  { to: '/', icon: House, labelKey: 'nav.overview' },
  { to: '/accounts', icon: Wallet, labelKey: 'nav.accounts' },
  { to: '/transactions', icon: ArrowLeftRight, labelKey: 'nav.transactions' },
  { to: '/sorting', icon: ListChecks, labelKey: 'nav.sorting' },
  { to: '/contracts', icon: Repeat, labelKey: 'nav.contracts' },
  { to: '/statistics', icon: ChartColumn, labelKey: 'nav.statistics' },
  { to: '/net-worth', icon: Scale, labelKey: 'nav.netWorth' },
  { to: '/forecast', icon: TrendingUp, labelKey: 'nav.forecast' },
  { to: '/questions', icon: MessageCircleQuestion, labelKey: 'nav.questions' },
  { to: '/budgets', icon: PiggyBank, labelKey: 'nav.budgets' },
  { to: '/goals', icon: Target, labelKey: 'nav.goals' },
  { to: '/projects', icon: FolderOpen, labelKey: 'nav.projects' },
  { to: '/taxes', icon: ReceiptText, labelKey: 'nav.taxes' },
  { to: '/categories', icon: Tags, labelKey: 'nav.categories' },
  { to: '/rules', icon: ListFilter, labelKey: 'nav.rules' },
  { to: '/household', icon: Users, labelKey: 'nav.household' },
  { to: '/bank-access', icon: Landmark, labelKey: 'nav.bankAccess' },
]

// The page of one account belongs to the accounts, the list behind a figure to the statistics, a
// conversation to the questions and the page of one project to the projects.
function active(path: string): boolean {
  const here = route.path.replace(/\/$/, '')
  const target = localePath(path).replace(/\/$/, '')
  if (path !== '/') {
    const nested =
      path === '/accounts' || path === '/statistics' || path === '/questions' || path === '/projects'
    return here === target || (nested && here.startsWith(`${target}/`))
  }
  const start = localePath('/').replace(/\/$/, '')
  return here === start
}
const { languages, language } = useAppearance()
const session = useSessionStore()
const personal = useSortingQuery(() => session.me?.personal_space_id ?? '')
const shared = useSortingQuery(() => session.me?.household?.id ?? '')
const badge = computed(() =>
  sortingBadge(personal.data.value, session.me?.household ? shared.data.value : undefined),
)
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
    <UiSidebarContent>
      <UiSidebarGroup>
        <UiSidebarGroupContent>
          <nav :aria-label="t('nav.label')">
            <UiSidebarMenu>
              <UiSidebarMenuItem v-for="item in items" :key="item.to">
                <UiSidebarMenuButton as-child :is-active="active(item.to)" class="max-md:h-11">
                  <NuxtLink :to="localePath(item.to)" :aria-current="active(item.to) ? 'page' : undefined">
                    <component :is="item.icon" aria-hidden="true" />
                    <span>{{ t(item.labelKey) }}</span>
                    <UiBadge v-if="item.to === '/sorting' && badge" variant="secondary">{{ badge }}</UiBadge>
                  </NuxtLink>
                </UiSidebarMenuButton>
              </UiSidebarMenuItem>
            </UiSidebarMenu>
          </nav>
        </UiSidebarGroupContent>
      </UiSidebarGroup>
    </UiSidebarContent>
    <UiSidebarFooter>
      <div class="px-2">
        <LegalLinks />
      </div>
      <CustomUserMenu
        v-if="session.me"
        v-model="language"
        variant="sidebar"
        :account-id="session.me.id"
        :name="name"
        :picture-url="session.pictureUrl"
        :locales="languages"
        :settings-to="localePath('/settings')"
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
