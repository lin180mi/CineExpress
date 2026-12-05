<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from "vue";
import { getApiErrorMessage } from "@/api/client";
import { fetchDashboardOverview, type DashboardOverview } from "@/api/dashboard";
import type { LogStats } from "@/api/logs";
import type { MediaOrganizeTask } from "@/api/mediaOrganize";
import type { NotificationItem } from "@/api/notifications";
import type { Account } from "@/api/types";
import type { StrmTask } from "@/api/strm";
import { fetchStrmScrapeItems, type StrmScrapeItem } from "@/api/strmScrape";
const SystemLogs = defineAsyncComponent(() => import("@/components/admin/SystemLogs.vue"));
import { useSectionTabRoute } from "@/composables/useSectionTabRoute";
import { useAdminPageLoading } from "@/composables/useAdminLoadingBar";
import { formatRelativeTimeAgo } from "@/utils/format";
import "@/styles/admin-shared.css";
import SvgIcon from "@/components/icons/SvgIcon.vue";

const OVERVIEW_TAB = "overview";
const LOGS_TAB = "logs";
const OVERVIEW_CACHE_KEY = "litepan:dashboard:overview:v1";
const VALID_TABS = [OVERVIEW_TAB, LOGS_TAB] as const;

const { activeTab, setActiveTab } = useSectionTabRoute(OVERVIEW_TAB, VALID_TABS);
const logPresetLevel = ref<string | number>("");
const logPresetSeq = ref(0);

const accounts = ref<Account[]>([]);
const strmTasks = ref<StrmTask[]>([]);
const organizeTasks = ref<MediaOrganizeTask[]>([]);
const notifications = ref<NotificationItem[]>([]);
const unreadCount = ref(0);
const logStats = ref<LogStats | null>(null);
const recentWorks = ref<StrmScrapeItem[]>([]);
const loading = ref(true);
const refreshing = ref(false);
const loadError = ref("");
const hasLoadedOverview = ref(false);
let overviewLoadSequence = 0;

useAdminPageLoading("dashboard", computed(() => activeTab.value === OVERVIEW_TAB && loading.value));

function applyOverview(data: DashboardOverview) {
  accounts.value = data.accounts ?? [];
  strmTasks.value = data.strm_tasks ?? [];
  organizeTasks.value = data.organize_tasks ?? [];
  notifications.value = data.notifications ?? [];
  unreadCount.value = Number(data.unread_count || 0);
  logStats.value = data.log_stats ?? null;
}

function restoreOverview() {
  try {
    const raw = sessionStorage.getItem(OVERVIEW_CACHE_KEY);
    if (!raw) return false;
    const data = JSON.parse(raw) as DashboardOverview;
    if (!Array.isArray(data.accounts)) return false;
    applyOverview(data);
    return true;
  } catch {
    sessionStorage.removeItem(OVERVIEW_CACHE_KEY);
    return false;
  }
}

function saveOverview(data: DashboardOverview) {
  try {
    sessionStorage.setItem(OVERVIEW_CACHE_KEY, JSON.stringify(data));
  } catch {}
}

if (restoreOverview()) {
  hasLoadedOverview.value = true;
  loading.value = false;
}

async function loadRecent(taskId: number, sequence: number) {
  if (!taskId) {
    recentWorks.value = [];
    return;
  }
  try {
    const response = await fetchStrmScrapeItems(taskId, { limit: 8, sort: "added_desc" });
    if (sequence === overviewLoadSequence) recentWorks.value = response.items;
  } catch {
    if (sequence === overviewLoadSequence) recentWorks.value = [];
  }
}

function normalizeStatus(status?: string) {
  return (status || "").trim().toLowerCase();
}

function isAccountAuthError(account: Account) {
  return account.is_active && ["token_expired", "failed"].includes(normalizeStatus(account.auth_status));
}

function isAccountCooldown(account: Account) {
  return account.is_active && normalizeStatus(account.auth_status) === "cooldown";
}

function latestTime(values: Array<string | undefined>) {
  let latest = 0;
  for (const value of values) {
    if (!value) continue;
    const time = new Date(value).getTime();
    if (!Number.isNaN(time) && time > latest) latest = time;
  }
  return latest > 0 ? new Date(latest).toISOString() : "";
}

const accountCount = computed(() => accounts.value.length);
const activeAccountCount = computed(() => accounts.value.filter((a) => a.is_active).length);
const authErrorAccountCount = computed(() => accounts.value.filter((a) => isAccountAuthError(a)).length);
const cooldownAccountCount = computed(() => accounts.value.filter((a) => isAccountCooldown(a)).length);
const recentErrorCount = computed(() => logStats.value?.recent_unacknowledged_errors ?? 0);

const systemStatus = computed(() => {
  if (authErrorAccountCount.value > 0) {
    return { label: `${authErrorAccountCount.value} 个账号需重新授权`, tone: "danger", action: "accounts" as const };
  }
  if (cooldownAccountCount.value > 0) {
    return { label: `${cooldownAccountCount.value} 个账号冷却中`, tone: "warn", action: "accounts" as const };
  }
  if (recentErrorCount.value > 0) {
    return { label: `${recentErrorCount.value} 条待确认错误`, tone: "warn", action: "logs" as const };
  }
  return { label: `${activeAccountCount.value}/${accountCount.value} 账号在线`, tone: "ok", action: "none" as const };
});

const generatedStrmCount = computed(() =>
  strmTasks.value.reduce((sum, task) => sum + (task.generated_count || 0), 0),
);
const latestOrganizeRun = computed(() => latestTime(organizeTasks.value.map((t) => t.last_run_at)));
const latestStrmScan = computed(() => latestTime(strmTasks.value.map((t) => t.last_scan)));

const organizeSummary = computed(() => {
  const failed = organizeTasks.value.filter((t) => (t.last_run_result?.failed ?? 0) > 0).length;
  if (failed > 0) return `${failed} 个任务有失败项`;
  const renamed = organizeTasks.value.reduce((sum, t) => sum + (t.last_run_result?.renamed ?? 0), 0);
  return renamed > 0 ? `最近整理 ${renamed} 项` : `${organizeTasks.value.length} 个整理规则`;
});

const pipelineSteps = computed(() => [
  {
    key: "organize",
    label: "目录整理",
    icon: "folder-open-regular",
    stat: organizeSummary.value,
    meta: formatRelativeTimeAgo(latestOrganizeRun.value, "按需预览并移动"),
    to: { name: "admin", query: { page: "tasks", tab: "organize" } },
  },
  {
    key: "automation",
    label: "自动联动",
    icon: "bolt",
    stat: "整理后自动生成 STRM 与刮削",
    meta: "查看触发规则与执行步骤",
    to: { name: "admin", query: { page: "tasks", tab: "automation" } },
  },
  {
    key: "strm",
    label: "STRM 媒体库",
    icon: "film",
    stat: `已生成 ${generatedStrmCount.value} 个文件`,
    meta: formatRelativeTimeAgo(latestStrmScan.value, `${strmTasks.value.length} 个任务`),
    to: { name: "admin", query: { page: "tasks", tab: "strm" } },
  },
]);

const sortedAccounts = computed(() =>
  [...accounts.value].sort((a, b) => {
    if (a.is_default !== b.is_default) return a.is_default ? -1 : 1;
    if (a.sort_order !== b.sort_order) return a.sort_order - b.sort_order;
    return a.id - b.id;
  }),
);

function driverLabel(account: Account) {
  return account.driver_card_name || account.driver_type;
}

function fallbackLogoText(account: Account) {
  return (driverLabel(account).trim()[0] || "L").toUpperCase();
}

function accountStatusClass(account: Account) {
  if (isAccountAuthError(account)) return "is-danger";
  if (isAccountCooldown(account) || !account.is_active) return "is-warn";
  return "is-ok";
}

function accountStatusLabel(account: Account) {
  if (isAccountAuthError(account)) return "认证失效";
  if (isAccountCooldown(account)) return "冷却中";
  if (!account.is_active) return "已停用";
  return "在线";
}

function openErrorLogs() {
  logPresetLevel.value = 40;
  logPresetSeq.value += 1;
  setActiveTab(LOGS_TAB);
}

function handleLogStatsAcked(next: LogStats) {
  logStats.value = next;
}

async function loadOverview() {
  const firstLoad = !hasLoadedOverview.value;
  const sequence = ++overviewLoadSequence;
  loading.value = firstLoad;
  refreshing.value = !firstLoad;
  loadError.value = "";
  try {
    const data = await fetchDashboardOverview();
    if (sequence !== overviewLoadSequence) return;
    applyOverview(data);
    void loadRecent(data.strm_tasks?.[0]?.id ?? 0, sequence);
    saveOverview(data);
    hasLoadedOverview.value = true;
  } catch (error) {
    if (sequence === overviewLoadSequence) {
      loadError.value = getApiErrorMessage(error, "概况加载失败，已保留上次数据");
    }
  } finally {
    if (sequence === overviewLoadSequence) {
      loading.value = false;
      refreshing.value = false;
    }
  }
}

onMounted(() => {
  void loadOverview();
});
</script>

<template>
  <div class="home-page">
    <template v-if="activeTab === OVERVIEW_TAB">
      <!-- 顶部主操作栏：清晰标题 + 状态胶囊 + 主操作 -->
      <header class="home-head">
        <div class="home-head__left">
          <h1>影视库</h1>
          <button
            v-if="systemStatus.action === 'logs'"
            type="button"
            class="status-pill status-pill--btn"
            :class="`is-${systemStatus.tone}`"
            @click="openErrorLogs"
          >
            <span class="status-dot" />
            <span>{{ systemStatus.label }}</span>
          </button>
          <RouterLink
            v-else-if="systemStatus.action === 'accounts'"
            class="status-pill status-pill--btn"
            :class="`is-${systemStatus.tone}`"
            :to="{ name: 'admin', query: { page: 'accounts' } }"
          >
            <span class="status-dot" />
            <span>{{ systemStatus.label }}</span>
          </RouterLink>
          <span v-else class="status-pill" :class="`is-${systemStatus.tone}`">
            <span class="status-dot" />
            <span>{{ systemStatus.label }}</span>
          </span>
        </div>

        <div class="home-head__actions">
          <button type="button" class="btn btn--secondary btn--sm" :disabled="refreshing" @click="loadOverview">
            <SvgIcon name="rotate-right" :size="14" :class="{ spin: refreshing }" />
            <span>刷新</span>
          </button>
          <RouterLink class="btn btn--primary btn--sm" :to="{ name: 'admin', query: { page: 'tasks', tab: 'organize' } }">
            <SvgIcon name="folder-open-regular" :size="14" />
            <span>整理新文件</span>
          </RouterLink>
        </div>
      </header>

      <div v-if="loadError" class="home-alert">
        <SvgIcon name="circle-info" :size="16" />
        <span>{{ loadError }}</span>
        <button type="button" class="text-btn" :disabled="refreshing" @click="loadOverview">重试</button>
      </div>

      <!-- 首屏核心：最近入库海报墙 -->
      <section class="card recent-section" aria-label="最近入库">
        <div class="card__head">
          <h2>最近入库</h2>
          <RouterLink class="head-link" :to="{ name: 'admin', query: { page: 'tools', tab: 'scrape' } }">
            <span>全部海报墙</span>
            <SvgIcon name="chevron-right" :size="12" />
          </RouterLink>
        </div>

        <div v-if="loading && !recentWorks.length" class="poster-skeleton">
          <div v-for="n in 8" :key="n" class="poster-skeleton__item" />
        </div>

        <div v-else-if="recentWorks.length" class="poster-strip">
          <RouterLink
            v-for="work in recentWorks"
            :key="work.id"
            class="poster-tile"
            :to="{ name: 'admin', query: { page: 'tools', tab: 'subtitles', work: work.title } }"
          >
            <div class="poster-tile__art">
              <img v-if="work.poster_url" :src="work.poster_url" loading="lazy" :alt="work.title" />
              <span v-else class="poster-tile__fallback">{{ work.title.slice(0, 1) }}</span>
            </div>
            <strong class="poster-tile__title" :title="work.title">{{ work.title }}</strong>
            <small class="poster-tile__meta">
              {{ work.media_type === "tv" ? "剧集" : "电影" }}
              <template v-if="work.year"> · {{ work.year }}</template>
            </small>
          </RouterLink>
        </div>

        <div v-else class="empty-inline">
          <p>本地片库还没有入库作品，去整理云盘目录或运行 STRM 刮削即可呈现海报。</p>
          <RouterLink class="btn btn--secondary btn--sm" :to="{ name: 'admin', query: { page: 'tasks', tab: 'organize' } }">
            前往目录整理
          </RouterLink>
        </div>
      </section>

      <!-- 下半区：整理主线 + 账号速览 -->
      <div class="home-grid">
        <section class="card pipeline-card" aria-label="影视入库流程">
          <div class="card__head">
            <h2>入库工作流</h2>
            <RouterLink class="head-link" :to="{ name: 'admin', query: { page: 'tools', tab: 'subtitles' } }">
              <span>补齐中文字幕</span>
              <SvgIcon name="chevron-right" :size="12" />
            </RouterLink>
          </div>

          <div class="pipeline-list">
            <RouterLink v-for="step in pipelineSteps" :key="step.key" class="pipeline-item" :to="step.to">
              <span class="pipeline-item__ico">
                <SvgIcon :name="step.icon" :size="18" />
              </span>
              <div class="pipeline-item__body">
                <strong>{{ step.label }}</strong>
                <span class="pipeline-item__stat">{{ step.stat }}</span>
                <small>{{ step.meta }}</small>
              </div>
              <SvgIcon name="chevron-right" :size="13" class="pipeline-item__arrow" />
            </RouterLink>
          </div>
        </section>

        <section class="card accounts-card" aria-label="网盘账号">
          <div class="card__head">
            <h2>网盘账号</h2>
            <RouterLink class="head-link" :to="{ name: 'admin', query: { page: 'accounts' } }">
              <span>管理</span>
              <SvgIcon name="chevron-right" :size="12" />
            </RouterLink>
          </div>

          <div v-if="sortedAccounts.length" class="acct-list">
            <RouterLink
              v-for="account in sortedAccounts"
              :key="account.id"
              class="acct-row"
              :to="{ name: 'admin', query: { page: 'accounts' } }"
            >
              <img
                v-if="account.driver_card_logo"
                class="acct-row__logo"
                :src="account.driver_card_logo"
                :alt="driverLabel(account)"
              />
              <span v-else class="acct-row__logo acct-row__logo--fallback">{{ fallbackLogoText(account) }}</span>
              <div class="acct-row__main">
                <strong>
                  {{ account.name }}
                  <span v-if="account.is_default" class="tag-default">默认</span>
                </strong>
                <small>{{ driverLabel(account) }}</small>
              </div>
              <span class="acct-badge" :class="accountStatusClass(account)">
                {{ accountStatusLabel(account) }}
              </span>
            </RouterLink>
          </div>
          <div v-else class="empty-inline">
            <p>尚未接入 115 或其他网盘账号。</p>
            <RouterLink class="btn btn--primary btn--sm" :to="{ name: 'admin', query: { page: 'accounts' } }">
              添加账号
            </RouterLink>
          </div>

          <div v-if="unreadCount > 0" class="unread-strip">
            <SvgIcon name="bell" :size="15" />
            <span>{{ unreadCount }} 条未读通知<template v-if="notifications[0]">：{{ notifications[0].title }}</template></span>
          </div>
        </section>
      </div>
    </template>

    <template v-else-if="activeTab === LOGS_TAB">
      <header class="home-head">
        <div class="home-head__left">
          <h1>系统日志</h1>
        </div>
      </header>
      <SystemLogs
        :preset-level="logPresetLevel"
        :preset-seq="logPresetSeq"
        @acked-errors="handleLogStatsAcked"
      />
    </template>
  </div>
</template>

<style scoped>
.home-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
  max-width: 1320px;
  margin: 0 auto;
}

.home-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.home-head__left {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.home-head h1 {
  margin: 0;
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.025em;
  color: var(--text);
}

.home-head__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 5px 11px;
  border-radius: var(--radius-pill);
  font-size: 12.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text-regular);
  text-decoration: none;
}

.status-pill--btn {
  cursor: pointer;
  transition: border-color 0.15s ease, transform 0.12s ease;
}

.status-pill--btn:hover {
  border-color: var(--brand);
}

.status-pill--btn:active {
  transform: scale(0.98);
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--success);
}

.status-pill.is-warn {
  background: var(--warning-soft);
  border-color: color-mix(in srgb, var(--warning) 35%, var(--border));
  color: var(--warning);
}

.status-pill.is-warn .status-dot {
  background: var(--warning);
}

.status-pill.is-danger {
  background: var(--danger-soft);
  border-color: color-mix(in srgb, var(--danger) 35%, var(--border));
  color: var(--danger);
}

.status-pill.is-danger .status-dot {
  background: var(--danger);
}

.home-alert {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 11px 14px;
  border-radius: var(--radius-md);
  background: var(--warning-soft);
  border: 1px solid color-mix(in srgb, var(--warning) 35%, var(--border));
  color: var(--text);
  font-size: 13px;
}

.home-alert span {
  flex: 1;
}

.text-btn {
  border: 0;
  background: transparent;
  color: var(--brand);
  font-weight: 600;
  cursor: pointer;
}

.card {
  background: var(--glass-surface-strong, var(--surface));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid var(--glass-border, var(--border));
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-card);
  padding: 20px 22px;
}

.card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.card__head h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  letter-spacing: -0.015em;
  color: var(--text);
}

.head-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
  font-weight: 600;
  color: var(--brand);
  text-decoration: none;
  transition: opacity 0.15s ease;
}

.head-link:hover {
  opacity: 0.78;
}

/* 最近入库海报行 */
.poster-strip,
.poster-skeleton {
  display: grid;
  grid-template-columns: repeat(8, minmax(0, 1fr));
  gap: 14px;
}

.poster-skeleton__item {
  aspect-ratio: 2 / 3;
  border-radius: 12px;
  background: var(--surface-sunken);
  animation: pulse 1.4s ease-in-out infinite;
}

@keyframes pulse {
  50% {
    opacity: 0.55;
  }
}

.poster-tile {
  min-width: 0;
  display: block;
  text-decoration: none;
  color: var(--text);
}

.poster-tile__art {
  aspect-ratio: 2 / 3;
  border-radius: 12px;
  overflow: hidden;
  background: var(--surface-sunken);
  border: 1px solid var(--border);
  display: grid;
  place-items: center;
  transition: transform 0.22s var(--ease-spring, ease), box-shadow 0.22s var(--ease-spring, ease), border-color 0.2s ease;
}

.poster-tile__art img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  transition: transform 0.28s var(--ease-spring, ease);
}

.poster-tile:hover .poster-tile__art {
  transform: translateY(-4px);
  border-color: color-mix(in srgb, var(--brand) 45%, var(--border));
  box-shadow: 0 12px 24px rgba(24, 24, 27, 0.12);
}

.poster-tile:hover .poster-tile__art img {
  transform: scale(1.03);
}

.poster-tile__fallback {
  font-size: 32px;
  font-weight: 700;
  color: var(--text-muted);
}

.poster-tile__title {
  display: block;
  margin-top: 8px;
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.poster-tile:hover .poster-tile__title {
  color: var(--brand);
}

.poster-tile__meta {
  display: block;
  margin-top: 2px;
  font-size: 12px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 下半区两栏 */
.home-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(300px, 0.85fr);
  gap: 18px;
  align-items: start;
}

.pipeline-list {
  display: grid;
  gap: 0;
}

.pipeline-item {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr) auto;
  align-items: center;
  gap: 14px;
  padding: 13px 10px;
  margin: 0 -10px;
  border-radius: var(--radius-md);
  border-bottom: 1px solid var(--border-soft);
  background: transparent;
  text-decoration: none;
  color: var(--text);
  transition: background 0.16s ease, transform 0.14s var(--ease-spring, ease);
}

.pipeline-item:last-child {
  border-bottom: 0;
  padding-bottom: 4px;
}

.pipeline-item:first-child {
  padding-top: 6px;
}

.pipeline-item:hover {
  background: var(--surface-muted);
}

.pipeline-item:active {
  transform: scale(0.99);
}

.pipeline-item__ico {
  width: 40px;
  height: 40px;
  border-radius: 11px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--brand);
}

.pipeline-item__body {
  min-width: 0;
  display: grid;
  gap: 2px;
}

.pipeline-item__body strong {
  font-size: 14.5px;
  font-weight: 600;
  color: var(--text);
}

.pipeline-item__stat {
  font-size: 13px;
  color: var(--text-regular);
  font-variant-numeric: tabular-nums;
}

.pipeline-item__body small {
  font-size: 12px;
  color: var(--text-muted);
}

.pipeline-item__arrow {
  color: var(--text-muted);
  transition: transform 0.16s ease, color 0.16s ease;
}

.pipeline-item:hover .pipeline-item__arrow {
  transform: translateX(3px);
  color: var(--brand);
}

/* 账号列表 */
.acct-list {
  display: grid;
  gap: 0;
}

.acct-row {
  display: grid;
  grid-template-columns: 38px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 11px 10px;
  margin: 0 -10px;
  border-radius: var(--radius-md);
  border-bottom: 1px solid var(--border-soft);
  background: transparent;
  text-decoration: none;
  color: var(--text);
  transition: background 0.15s ease;
}

.acct-row:first-child {
  padding-top: 6px;
}

.acct-row:last-child {
  border-bottom: 0;
  padding-bottom: 4px;
}

.acct-row:hover {
  background: var(--surface-muted);
}

.acct-row__logo {
  width: 38px;
  height: 38px;
  border-radius: 10px;
  object-fit: contain;
  background: var(--surface);
  border: 1px solid var(--border-soft);
}

.acct-row__logo--fallback {
  display: grid;
  place-items: center;
  font-weight: 700;
  color: var(--brand);
  background: var(--accent-soft);
}

.acct-row__main {
  min-width: 0;
}

.acct-row__main strong {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.acct-row__main small {
  display: block;
  font-size: 12px;
  color: var(--text-muted);
}

.tag-default {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-weight: 600;
  background: var(--accent-soft);
  color: var(--brand);
}

.acct-badge {
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  font-size: 12px;
  font-weight: 600;
}

.acct-badge.is-ok {
  background: var(--success-soft);
  color: var(--success);
}

.acct-badge.is-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.acct-badge.is-danger {
  background: var(--danger-soft);
  color: var(--danger);
}

.unread-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--info-soft);
  color: var(--accent-text);
  font-size: 12.5px;
  font-weight: 500;
}

.empty-inline {
  padding: 20px 12px;
  text-align: center;
  color: var(--text-muted);
  font-size: 13.5px;
}

.empty-inline p {
  margin: 0 0 12px;
}

@media (max-width: 1160px) {
  .poster-strip,
  .poster-skeleton {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .home-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .card {
    padding: 16px;
  }

  .poster-strip,
  .poster-skeleton {
    display: grid;
    grid-template-columns: none;
    grid-auto-flow: column;
    grid-auto-columns: 124px;
    overflow-x: auto;
    padding-bottom: 4px;
    scroll-snap-type: x proximity;
    scrollbar-width: none;
  }

  .poster-strip::-webkit-scrollbar {
    display: none;
  }

  .poster-tile {
    scroll-snap-align: start;
  }
}

@media (prefers-reduced-motion: reduce) {
  .poster-tile__art,
  .poster-tile__art img,
  .pipeline-item,
  .pipeline-item__arrow {
    transition: none;
  }
  .poster-tile:hover .poster-tile__art,
  .poster-tile:hover .poster-tile__art img,
  .pipeline-item:hover {
    transform: none;
  }
  .poster-skeleton__item {
    animation: none;
  }
}
</style>
