<script setup lang="ts">
import SvgIcon from "@/components/icons/SvgIcon.vue";
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import AdminAccountChip from "@/components/admin/AdminAccountChip.vue";
import AdminGlobalActions from "@/components/admin/AdminGlobalActions.vue";
import AdminNavIcon from "@/components/admin/AdminNavIcon.vue";
import BrandLogo from "@/components/base/BrandLogo.vue";
import { useAdminLoadingBar } from "@/composables/useAdminLoadingBar";

interface NavItem {
  key: string;
  label: string;
  icon: string;
}

interface SidebarEntry {
  id: string;
  label: string;
  icon: string;
  page?: string;
  tab?: string;
  action?: "home";
  match: (page: string, tab: string) => boolean;
}

const SIDEBAR_COLLAPSED_KEY = "litepan-admin-sidebar-collapsed";
const OTHER_GROUP_KEY = "litepan-admin-other-open";
const MOBILE_BREAKPOINT = 768;

const primaryNav: SidebarEntry[] = [
  {
    id: "home",
    label: "影视主页",
    icon: "home",
    page: "dashboard",
    tab: "overview",
    match: (p, t) => p === "dashboard" && t !== "logs",
  },
  {
    id: "wall",
    label: "海报墙",
    icon: "images",
    page: "tools",
    tab: "scrape",
    match: (p, t) => p === "tools" && (!t || t === "scrape"),
  },
  {
    id: "subtitles",
    label: "字幕管理",
    icon: "closed-captioning-regular",
    page: "tools",
    tab: "subtitles",
    match: (p, t) => p === "tools" && t === "subtitles",
  },
  {
    id: "pipeline",
    label: "整理与入库",
    icon: "folder-open-regular",
    page: "tasks",
    tab: "organize",
    match: (p, t) => p === "tasks" && t !== "cache",
  },
  {
    id: "accounts",
    label: "网盘账号",
    icon: "hdd",
    page: "accounts",
    match: (p) => p === "accounts",
  },
];

const otherNav: SidebarEntry[] = [
  {
    id: "files",
    label: "网盘文件",
    icon: "folder",
    action: "home",
    match: () => false,
  },
  {
    id: "cache",
    label: "缓存任务",
    icon: "box-archive",
    page: "tasks",
    tab: "cache",
    match: (p, t) => p === "tasks" && t === "cache",
  },
  {
    id: "enhanced",
    label: "增强工具",
    icon: "toolbox",
    page: "tools",
    tab: "enhanced",
    match: (p, t) => p === "tools" && t === "enhanced",
  },
  {
    id: "backup",
    label: "备份管理",
    icon: "clock-rotate-left",
    page: "tools",
    tab: "backup",
    match: (p, t) => p === "tools" && t === "backup",
  },
  {
    id: "cross-transfer",
    label: "跨盘传输",
    icon: "right-left",
    page: "cross-transfer",
    tab: "plain",
    match: (p) => p === "cross-transfer",
  },
  {
    id: "share",
    label: "共享与挂载",
    icon: "share-alt",
    page: "share",
    tab: "webdav",
    match: (p) => p === "share",
  },
  {
    id: "logs",
    label: "系统日志",
    icon: "file-lines",
    page: "dashboard",
    tab: "logs",
    match: (p, t) => p === "dashboard" && t === "logs",
  },
  {
    id: "settings",
    label: "系统设置",
    icon: "cogs",
    page: "settings",
    tab: "security",
    match: (p) => p === "settings",
  },
];

const mobileTabs = [
  { id: "home", label: "主页", entry: primaryNav[0] },
  { id: "wall", label: "海报墙", entry: primaryNav[1] },
  { id: "pipeline", label: "整理", entry: primaryNav[3] },
  { id: "subtitles", label: "字幕", entry: primaryNav[2] },
];

const props = withDefaults(
  defineProps<{
    nav: NavItem[];
    modelValue: string;
    pageTitle?: string;
    crumbs?: Array<{ label: string; to?: { page: string; tab?: string } }>;
    lockedKeys?: string[];
    homeReturnMode?: "sidebar" | "top_icon";
  }>(),
  { homeReturnMode: "top_icon" },
);

const emit = defineEmits<{
  "update:modelValue": [string];
  preload: [string];
  logout: [];
  goHome: [];
  navigate: [{ page: string; tab?: string }];
}>();

const route = useRoute();
const sidebarCollapsed = ref(false);
const mobileDrawerOpen = ref(false);
const isMobile = ref(false);
const otherExpanded = ref(false);
const { visible: pageLoadingVisible } = useAdminLoadingBar();

const currentTab = computed(() => String(route.query.tab ?? "").trim());
const sidebarCompact = computed(() => !isMobile.value && sidebarCollapsed.value);
const inOtherSection = computed(() =>
  otherNav.some((item) => item.match(props.modelValue, currentTab.value)),
);
const mobileMoreActive = computed(
  () => mobileDrawerOpen.value || props.modelValue === "accounts" || inOtherSection.value,
);

const sidebarToggleLabel = computed(() => {
  if (isMobile.value) return mobileDrawerOpen.value ? "关闭菜单" : "打开菜单";
  return sidebarCollapsed.value ? "展开侧栏" : "收起侧栏";
});

function isEntryLocked(entry: SidebarEntry): boolean {
  if (!props.lockedKeys?.length) return false;
  if (entry.action === "home") return true;
  return Boolean(entry.page && props.lockedKeys.includes(entry.page));
}

function isEntryActive(entry: SidebarEntry): boolean {
  return entry.match(props.modelValue, currentTab.value);
}

function readPrefs() {
  try {
    sidebarCollapsed.value = localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === "1";
    otherExpanded.value = localStorage.getItem(OTHER_GROUP_KEY) === "1";
  } catch {
    sidebarCollapsed.value = false;
    otherExpanded.value = false;
  }
}

function persistCollapsedPref() {
  try {
    localStorage.setItem(SIDEBAR_COLLAPSED_KEY, sidebarCollapsed.value ? "1" : "0");
  } catch {}
}

function toggleOtherGroup() {
  otherExpanded.value = !otherExpanded.value;
  try {
    localStorage.setItem(OTHER_GROUP_KEY, otherExpanded.value ? "1" : "0");
  } catch {}
}

function syncViewport() {
  isMobile.value = window.innerWidth <= MOBILE_BREAKPOINT;
  if (!isMobile.value) mobileDrawerOpen.value = false;
}

function syncSidebarWidthVar() {
  const width = isMobile.value ? "0px" : sidebarCollapsed.value ? "68px" : "232px";
  document.documentElement.style.setProperty("--sidebar-width", width);
}

function toggleSidebar() {
  if (isMobile.value) {
    mobileDrawerOpen.value = !mobileDrawerOpen.value;
    return;
  }
  sidebarCollapsed.value = !sidebarCollapsed.value;
  persistCollapsedPref();
}

function closeMobileDrawer() {
  mobileDrawerOpen.value = false;
}

function selectEntry(entry: SidebarEntry) {
  if (isEntryLocked(entry)) return;
  if (entry.action === "home") {
    emit("goHome");
    closeMobileDrawer();
    return;
  }
  if (!entry.page) return;
  emit("navigate", entry.tab ? { page: entry.page, tab: entry.tab } : { page: entry.page });
  closeMobileDrawer();
}

function preloadEntry(entry: SidebarEntry) {
  if (entry.page) emit("preload", entry.page);
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Escape" && mobileDrawerOpen.value) closeMobileDrawer();
}

watch(
  [inOtherSection, () => props.lockedKeys?.length ?? 0],
  ([inOther, lockedCount]) => {
    if (inOther || lockedCount > 0) otherExpanded.value = true;
  },
  { immediate: true },
);

onMounted(() => {
  readPrefs();
  if (inOtherSection.value || (props.lockedKeys?.length ?? 0) > 0) {
    otherExpanded.value = true;
  }
  syncViewport();
  syncSidebarWidthVar();
  window.addEventListener("resize", syncViewport);
  window.addEventListener("keydown", onKeydown);
});

watch([sidebarCollapsed, isMobile], () => {
  syncSidebarWidthVar();
});

watch(mobileDrawerOpen, (open) => {
  if (typeof document === "undefined") return;
  document.body.style.overflow = open && isMobile.value ? "hidden" : "";
});

onBeforeUnmount(() => {
  window.removeEventListener("resize", syncViewport);
  window.removeEventListener("keydown", onKeydown);
  document.body.style.overflow = "";
  document.documentElement.style.removeProperty("--sidebar-width");
});
</script>

<template>
  <div
    class="admin"
    :class="{
      'admin--collapsed': sidebarCompact,
      'admin--drawer-open': isMobile && mobileDrawerOpen,
      'admin--mobile': isMobile,
    }"
  >
    <div
      v-if="isMobile"
      class="sidebar-backdrop"
      :class="{ 'sidebar-backdrop--visible': mobileDrawerOpen }"
      aria-hidden="true"
      @click="closeMobileDrawer"
    />

    <aside class="sidebar">
      <header class="sidebar__header">
        <button
          type="button"
          class="brand-btn"
          :title="!isMobile ? (sidebarCollapsed ? '展开侧栏' : '收起侧栏') : 'CineExpress'"
          @click="!isMobile && toggleSidebar()"
        >
          <BrandLogo size="sm" :show-name="!sidebarCompact" />
        </button>
      </header>

      <nav class="sidebar__nav" aria-label="主导航">
        <div class="nav-group">
          <button
            v-for="item in primaryNav"
            :key="item.id"
            type="button"
            class="nav-item"
            :title="sidebarCompact ? item.label : undefined"
            :aria-label="item.label"
            :aria-current="isEntryActive(item) ? 'page' : undefined"
            :class="{
              'nav-item--active': isEntryActive(item),
              'nav-item--locked': isEntryLocked(item),
            }"
            :disabled="isEntryLocked(item)"
            @pointerenter="preloadEntry(item)"
            @focus="preloadEntry(item)"
            @click="selectEntry(item)"
          >
            <AdminNavIcon :name="item.icon" class="nav-item__icon" />
            <span class="nav-item__label">{{ item.label }}</span>
          </button>
        </div>

        <div class="nav-divider" />

        <div class="nav-group nav-group--other">
          <button
            v-if="!sidebarCompact"
            type="button"
            class="other-toggle"
            :aria-expanded="otherExpanded"
            @click="toggleOtherGroup"
          >
            <span>其他功能</span>
            <SvgIcon
              name="chevron-down"
              :size="12"
              class="other-toggle__chev"
              :class="{ 'is-open': otherExpanded }"
            />
          </button>

          <Transition name="group-slide">
            <div v-show="sidebarCompact || otherExpanded" class="other-items">
              <button
                v-for="item in otherNav"
                :key="item.id"
                type="button"
                class="nav-item nav-item--sub"
                :title="sidebarCompact ? item.label : undefined"
                :aria-label="item.label"
                :aria-current="isEntryActive(item) ? 'page' : undefined"
                :class="{
                  'nav-item--active': isEntryActive(item),
                  'nav-item--locked': isEntryLocked(item),
                }"
                :disabled="isEntryLocked(item)"
                @pointerenter="preloadEntry(item)"
                @focus="preloadEntry(item)"
                @click="selectEntry(item)"
              >
                <AdminNavIcon :name="item.icon" class="nav-item__icon" />
                <span class="nav-item__label">{{ item.label }}</span>
              </button>
            </div>
          </Transition>
        </div>
      </nav>

      <footer class="sidebar__footer">
        <AdminAccountChip :compact="sidebarCompact" @logout="emit('logout')" />
      </footer>
    </aside>

    <header class="global-chrome">
      <button
        v-if="isMobile"
        type="button"
        class="sidebar-toggle"
        :class="{ 'sidebar-toggle--active': mobileDrawerOpen }"
        :aria-label="sidebarToggleLabel"
        :aria-expanded="mobileDrawerOpen"
        @click="toggleSidebar"
      >
        <SvgIcon :name="mobileDrawerOpen ? 'hand-close' : 'hand-menu'" :size="18" />
      </button>

      <div v-if="crumbs?.length" class="global-chrome__context global-chrome__context--crumbs">
        <template v-for="(crumb, i) in crumbs" :key="`${crumb.label}-${i}`">
          <button
            v-if="crumb.to"
            type="button"
            class="global-chrome__crumb-link"
            @click="emit('navigate', crumb.to)"
          >
            {{ crumb.label }}
          </button>
          <span v-else class="global-chrome__crumb-current">{{ crumb.label }}</span>
          <span v-if="i < crumbs.length - 1" class="global-chrome__sep">/</span>
        </template>
      </div>
      <div v-else-if="pageTitle" class="global-chrome__context">
        <span class="global-chrome__title">{{ pageTitle }}</span>
      </div>

      <span v-if="isMobile && crumbs?.length" class="mobile-page-title">
        {{ crumbs[crumbs.length - 1]?.label }}
      </span>

      <div class="global-chrome__spacer" />

      <AdminGlobalActions
        :show-home-return="homeReturnMode === 'top_icon'"
        @go-home="emit('goHome')"
      />

      <Transition name="admin-loading-bar">
        <div v-if="pageLoadingVisible" class="global-loading-bar" aria-hidden="true">
          <span />
        </div>
      </Transition>
    </header>

    <main class="admin__body">
      <slot />
    </main>

    <!-- 移动端底部拇指可达导航栏 -->
    <nav v-if="isMobile && !lockedKeys?.length" class="mobile-bottom-nav" aria-label="快捷导航">
      <button
        v-for="tab in mobileTabs"
        :key="tab.id"
        type="button"
        class="mobile-tab"
        :class="{ 'is-active': isEntryActive(tab.entry) && !mobileDrawerOpen }"
        @click="selectEntry(tab.entry)"
      >
        <SvgIcon :name="tab.entry.icon" :size="19" />
        <span>{{ tab.label }}</span>
      </button>
      <button
        type="button"
        class="mobile-tab"
        :class="{ 'is-active': mobileMoreActive }"
        @click="toggleSidebar"
      >
        <SvgIcon name="hand-menu" :size="19" />
        <span>更多</span>
      </button>
    </nav>
  </div>
</template>

<style scoped>
.admin {
  --admin-chrome-h: 52px;
  --sidebar-width: 232px;
  display: grid;
  grid-template-columns: var(--sidebar-width) minmax(0, 1fr);
  grid-template-rows: var(--admin-chrome-h) minmax(0, 1fr);
  height: 100vh;
  overflow: hidden;
  background: var(--bg-canvas, var(--bg));
}

.admin--collapsed {
  --sidebar-width: 68px;
}

.admin--mobile {
  --sidebar-width: 0px;
  grid-template-columns: minmax(0, 1fr);
}

.sidebar-backdrop {
  display: none;
}

.sidebar {
  grid-column: 1;
  grid-row: 1 / -1;
  z-index: 120;
  position: relative;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--admin-sidebar-bg);
  backdrop-filter: blur(18px);
  -webkit-backdrop-filter: blur(18px);
  border-right: 1px solid var(--admin-sidebar-border);
  color: var(--admin-sidebar-text);
  transition: transform 0.24s var(--ease-spring, ease), box-shadow 0.24s ease;
}

.sidebar__header {
  flex-shrink: 0;
  height: 62px;
  padding: 0 14px;
  display: flex;
  align-items: center;
}

.brand-btn {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--admin-sidebar-text);
  cursor: pointer;
  transition: background 0.16s ease;
}

.brand-btn:hover {
  background: var(--admin-nav-hover-bg);
}

.brand-mark {
  width: 30px;
  height: 30px;
  border-radius: 9px;
  flex: none;
  display: grid;
  place-items: center;
  background: var(--brand);
  color: #ffffff;
  box-shadow: 0 2px 8px rgba(37, 99, 235, 0.28);
}

.brand-mark svg {
  width: 17px;
  height: 17px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.9;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.brand-name {
  font-size: 16px;
  font-weight: 700;
  letter-spacing: -0.025em;
  white-space: nowrap;
}

.sidebar__nav {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 6px 12px 14px;
  overflow-y: auto;
  scrollbar-width: thin;
}

.nav-group {
  display: grid;
  gap: 3px;
}

.nav-divider {
  height: 1px;
  margin: 12px 8px 10px;
  background: var(--admin-sidebar-border);
}

.other-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 6px 10px;
  margin-bottom: 4px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--admin-sidebar-muted);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: color 0.15s ease, background 0.15s ease;
}

.other-toggle:hover {
  color: var(--admin-sidebar-text);
  background: var(--admin-nav-hover-bg);
}

.other-toggle__chev {
  transition: transform 0.2s var(--ease-spring, ease);
}

.other-toggle__chev.is-open {
  transform: rotate(180deg);
}

.other-items {
  display: grid;
  gap: 2px;
}

.group-slide-enter-active,
.group-slide-leave-active {
  transition: opacity 0.16s ease, transform 0.16s var(--ease-spring, ease);
}

.group-slide-enter-from,
.group-slide-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

.nav-item {
  display: flex;
  align-items: center;
  height: 40px;
  padding: 0 12px;
  width: 100%;
  text-align: left;
  border: none;
  background: transparent;
  color: var(--admin-sidebar-muted);
  border-radius: 10px;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  transition: background 0.16s ease, color 0.16s ease, box-shadow 0.16s ease, transform 0.12s ease;
}

.nav-item--sub {
  height: 36px;
  font-size: 13.5px;
}

.nav-item:hover:not(.nav-item--active):not(:disabled) {
  background: var(--admin-nav-hover-bg);
  color: var(--admin-sidebar-text);
}

.nav-item:active:not(:disabled) {
  transform: scale(0.985);
}

.nav-item--active,
.nav-item--active:hover {
  background: var(--admin-nav-active-bg);
  color: var(--admin-nav-active-color);
  font-weight: 600;
  box-shadow: var(--admin-nav-active-shadow);
}

.nav-item--active .nav-item__icon {
  color: var(--brand);
}

.nav-item--locked,
.nav-item:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.nav-item__icon {
  margin-right: 10px;
  flex-shrink: 0;
  color: inherit;
}

.nav-item__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar__footer {
  flex-shrink: 0;
  padding: 12px;
  border-top: 1px solid var(--admin-footer-border);
}

.admin--collapsed .sidebar__header {
  padding: 0 10px;
}

.admin--collapsed .brand-btn {
  justify-content: center;
  padding: 6px 0;
}

.admin--collapsed .sidebar__nav {
  padding: 6px 10px 12px;
}

.admin--collapsed .nav-item {
  justify-content: center;
  padding: 0;
}

.admin--collapsed .nav-item__icon {
  margin-right: 0;
}

.admin--collapsed .nav-item__label {
  display: none;
}

.admin--collapsed .sidebar__footer {
  padding: 10px 8px;
}

.sidebar-toggle {
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  transition: var(--transition);
}

.sidebar-toggle:hover,
.sidebar-toggle--active {
  color: var(--brand);
  background: var(--surface-sunken);
}

.global-chrome {
  grid-column: 1 / -1;
  grid-row: 1;
  position: relative;
  z-index: 50;
  height: var(--admin-chrome-h);
  display: flex;
  align-items: center;
  gap: 10px;
  padding-left: calc(var(--sidebar-width) + 28px);
  padding-right: 24px;
  background: var(--glass-surface, color-mix(in srgb, var(--bg) 88%, var(--surface)));
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border-bottom: 1px solid var(--glass-border, var(--border));
}

.global-chrome__context {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 13px;
}

.global-chrome__crumb-link {
  border: none;
  background: transparent;
  padding: 3px 6px;
  border-radius: 6px;
  color: var(--text-muted);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: color 0.15s ease, background 0.15s ease;
}

.global-chrome__crumb-link:hover {
  color: var(--text);
  background: var(--surface-sunken);
}

.global-chrome__crumb-current,
.global-chrome__title {
  color: var(--text);
  font-weight: 600;
  white-space: nowrap;
}

.global-chrome__sep {
  flex-shrink: 0;
  color: var(--border);
}

.mobile-page-title {
  font-size: 15px;
  font-weight: 700;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.global-chrome__spacer {
  flex: 1;
  min-width: 8px;
}

.global-loading-bar {
  position: absolute;
  left: var(--sidebar-width);
  right: 0;
  bottom: -1px;
  height: 2px;
  overflow: hidden;
  pointer-events: none;
}

.global-loading-bar span {
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent 0%, var(--brand) 50%, transparent 100%);
  transform: translateX(-100%);
  animation: admin-loading-slide 0.9s ease-in-out infinite;
}

@keyframes admin-loading-slide {
  to {
    transform: translateX(100%);
  }
}

.admin__body {
  grid-column: 2;
  grid-row: 2;
  min-height: 0;
  padding: 24px 28px 36px;
  overflow-x: clip;
  overflow-y: auto;
  background: transparent;
}

.mobile-bottom-nav {
  display: none;
}

@media (max-width: 768px) {
  .sidebar-backdrop {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 110;
    background: rgba(24, 24, 27, 0.36);
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.2s ease;
  }

  .sidebar-backdrop--visible {
    opacity: 1;
    pointer-events: auto;
  }

  .sidebar {
    position: fixed;
    top: 0;
    left: 0;
    width: min(272px, 84vw);
    height: 100vh;
    transform: translateX(-100%);
  }

  .admin--drawer-open .sidebar {
    transform: translateX(0);
    box-shadow: var(--shadow-pop);
  }

  .global-chrome {
    --admin-chrome-h: 48px;
    grid-column: 1;
    padding-left: 12px;
    padding-right: 12px;
  }

  .global-chrome__context {
    display: none;
  }

  .global-loading-bar {
    left: 0;
  }

  .admin__body {
    grid-column: 1;
    padding: 16px 14px calc(76px + env(safe-area-inset-bottom, 0px));
  }

  .mobile-bottom-nav {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 90;
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    padding: 6px 6px calc(6px + env(safe-area-inset-bottom, 0px));
    background: var(--surface);
    border-top: 1px solid var(--border);
    box-shadow: 0 -2px 10px rgba(0, 0, 0, 0.04);
  }

  .mobile-tab {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    padding: 5px 4px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    color: var(--text-muted);
    font-size: 11px;
    font-weight: 500;
    cursor: pointer;
    transition: color 0.15s ease, transform 0.12s ease;
  }

  .mobile-tab:active {
    transform: scale(0.94);
  }

  .mobile-tab.is-active {
    color: var(--brand);
    font-weight: 600;
  }
}

@media (prefers-reduced-motion: reduce) {
  .sidebar,
  .nav-item,
  .other-toggle__chev,
  .mobile-tab {
    transition: none;
  }
  .global-loading-bar span {
    animation: none;
    transform: none;
    background: var(--brand);
  }
}
</style>
