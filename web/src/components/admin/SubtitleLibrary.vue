<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import SvgIcon from "@/components/icons/SvgIcon.vue";
import { http } from "@/api/client";

type Media = { File: string; Group: string; Season: string; Poster: string; Subtitles: string[] };
type SubtitleCandidate = {
  Title: string;
  Name: string;
  URL: string;
  Source: string;
  Language: string;
  PageOnly: boolean;
};
type Search = { items: SubtitleCandidate[]; title: string; ai: boolean; note: string };
type Job = {
  Files: string[] | null;
  Group: string;
  Status: string;
  Current: string;
  Results: Record<string, string> | null;
  Failed: Record<string, boolean> | null;
};
type Alignment = {
  file: string;
  name: string;
  status: "running" | "done" | "failed";
  output?: string;
  offset_ms?: number;
  error?: string;
};

const route = useRoute();
const router = useRouter();
const endpoint = "/admin/subtitles";

const rows = ref<Media[]>([]);
const filter = ref(String(route.query.keyword ?? ""));
const group = ref("");
const file = ref("");
const lang = ref("zh");
const result = ref<Search>();
const message = ref("");
const busy = ref(false);
const importingUrl = ref("");
const importedUrls = ref<Record<string, string>>({});
const statusFilter = ref("全部状态");
const typeFilter = ref("全部类型");
const order = ref("海报优先");
const page = ref(1);
const pageSize = 30;
const failedImages = ref(new Set<string>());
const seasonTab = ref("");
const job = ref<Job>();
const alignment = ref<Alignment | null>(null);
const embedded = ref<Record<string, boolean>>({});
const focusFile = ref<HTMLElement>();

const base = (s: string) => s.split("/").pop()?.replace(/\.strm$/i, "") || s;

function title(path: string) {
  return (
    base(path)
      .replace(/\s*[({](?:19|20)\d{2}[)}].*$/, "")
      .replace(/\s*\{tmdb-\d+\}.*/i, "")
      .trim() || base(path)
  );
}

function chineseStatus(item: Media) {
  let unknown = false;
  const prefix = base(item.File).length;
  for (const name of item.Subtitles) {
    const tag = name.slice(prefix + 1).replace(/\.[^.]+$/, "").toLowerCase();
    if (/(?:^|[._ -])(?:zh|chi|zho|chs|cht|sc|tc|zhcn|zhtw|chinese)(?:$|[._ -])|中文|简体|繁体|簡體|繁體|中英/.test(tag)) {
      return "yes";
    }
    if (!/(?:^|[._ -])(?:en|eng|english|ja|jpn|ko|kor|fr|fra|de|deu|es|spa)(?:$|[._ -])/.test(tag)) {
      unknown = true;
    }
  }
  return unknown ? "unknown" : "no";
}

function languageLabel(item: Media) {
  const status = chineseStatus(item);
  return status === "yes" ? "有中文" : status === "no" ? "缺中文" : "待确认";
}

function episodeCode(item: Media) {
  return item.File.split("/").pop()?.match(/S\d+E\d+/i)?.[0]?.toUpperCase() || base(item.File);
}

const groups = computed(() => {
  const works = new Map<string, { media: Media; count: number; missing: number; unknown: number; episodes: number }>();
  for (const media of rows.value) {
    if (!media.Group.toLowerCase().includes(filter.value.toLowerCase())) continue;
    const work = works.get(media.Group) ?? { media, count: 0, missing: 0, unknown: 0, episodes: 0 };
    if (!work.media.Poster && media.Poster) work.media = media;
    work.count += media.Subtitles.length;
    work.episodes++;
    const status = chineseStatus(media);
    if (status === "no") work.missing++;
    if (status === "unknown") work.unknown++;
    works.set(media.Group, work);
  }
  return Array.from(works.values());
});

const visible = computed(() =>
  groups.value
    .filter((w) => {
      if ((typeFilter.value === "剧集" && !w.media.Season) || (typeFilter.value === "电影" && w.media.Season)) {
        return false;
      }
      switch (statusFilter.value) {
        case "缺中文字幕":
          return w.missing > 0;
        case "有中文字幕":
          return w.episodes > w.missing + w.unknown;
        case "语言待确认":
          return w.unknown > 0;
        default:
          return true;
      }
    })
    .sort((a, b) => {
      if (order.value === "海报优先") {
        const diff =
          Number(Boolean(b.media.Poster)) - Number(Boolean(a.media.Poster)) ||
          Number(Boolean(b.media.Season)) - Number(Boolean(a.media.Season));
        if (diff) return diff;
      }
      if (order.value === "缺字幕最多" && a.missing !== b.missing) return b.missing - a.missing;
      return title(a.media.Group).localeCompare(title(b.media.Group), "zh-CN");
    }),
);

const pages = computed(() => Math.max(1, Math.ceil(visible.value.length / pageSize)));
const cards = computed(() => visible.value.slice((page.value - 1) * pageSize, page.value * pageSize));

watch([filter, statusFilter, typeFilter, order], () => {
  page.value = 1;
});
watch(pages, (n) => {
  page.value = Math.min(page.value, n);
});

const episodes = computed(() => rows.value.filter((x) => x.Group === group.value));
const isSeries = computed(() => seasons.value.some(Boolean));
const seasons = computed(() => [...new Set(episodes.value.map((x) => x.Season))].filter(Boolean));
const selectedEpisodes = computed(() =>
  episodes.value.filter((row) => !seasonTab.value || row.Season === seasonTab.value),
);
const current = computed(() => episodes.value.find((x) => x.File === file.value));
const poster = computed(() => episodes.value.find((row) => row.Poster)?.Poster);

const outcomes = computed(() => job.value?.Results ?? {});
const batch = computed(() => ["running", "stopping"].includes(job.value?.Status ?? ""));
const jobLabel = computed(
  () => ({ running: "正在处理", stopping: "正在停止", paused: "已暂停", done: "处理完成" }[job.value?.Status ?? ""] ?? ""),
);
const completed = computed(() => Object.keys(outcomes.value).length);

function isPendingEpisode(x: Media) {
  return !embedded.value[group.value] && !embedded.value[x.File] && chineseStatus(x) === "no";
}

const pendingEpisodes = computed(() => episodes.value.filter(isPendingEpisode));
const seasonPendingCount = computed(() => selectedEpisodes.value.filter(isPendingEpisode).length);

function seasonMissingCount(season: string) {
  return episodes.value.filter((x) => x.Season === season && isPendingEpisode(x)).length;
}

function episodeStateTone(ep: Media) {
  if (embedded.value[group.value] || embedded.value[ep.File]) return "embedded";
  const st = chineseStatus(ep);
  if (st === "yes") return "ok";
  if (st === "unknown") return "warn";
  return "missing";
}

function select(g: string, f = "") {
  if (g !== group.value) {
    seasonTab.value = "";
  }
  group.value = g;
  result.value = undefined;
  importedUrls.value = {};
  message.value = "";
  if (g && !f) {
    const list = rows.value.filter((x) => x.Group === g);
    const firstPending = list.find((x) => !embedded.value[g] && !embedded.value[x.File] && chineseStatus(x) === "no");
    file.value = (firstPending ?? list[0])?.File ?? "";
  } else {
    file.value = f;
  }
}

function openEpisode(row: Media) {
  file.value = row.File;
  result.value = undefined;
  importedUrls.value = {};
  message.value = "";
  if (window.innerWidth <= 960) {
    requestAnimationFrame(() => focusFile.value?.scrollIntoView({ behavior: "smooth", block: "nearest" }));
  }
}

function backToWall() {
  select("");
  if (route.query.work) {
    const next = { ...route.query };
    delete next.work;
    void router.replace({ query: next });
  }
}

function tryAutoOpenFromQuery() {
  if (route.query.tab !== "subtitles") return;
  const workQuery = String(route.query.work ?? "").trim();
  const keywordQuery = String(route.query.keyword ?? "").trim();
  if (keywordQuery) filter.value = keywordQuery;
  const target = workQuery || keywordQuery;
  if (!target || !rows.value.length) return;
  const lower = target.toLowerCase();
  const exact = rows.value.find((r) => title(r.Group).toLowerCase() === lower);
  const partial = exact ?? (workQuery ? rows.value.find((r) => r.Group.toLowerCase().includes(lower)) : undefined);
  if (partial) {
    select(partial.Group, partial.Season ? "" : partial.File);
  }
}

watch(
  () => [route.query.work, route.query.keyword, route.query.tab] as const,
  ([w, k, t]) => {
    if (t !== "subtitles") return;
    if (k !== undefined) filter.value = String(k ?? "");
    if (w || k) tryAutoOpenFromQuery();
  },
);

async function run(action: () => Promise<void>) {
  busy.value = true;
  message.value = "";
  try {
    await action();
  } catch (e) {
    message.value = e instanceof Error ? e.message : "操作失败";
  } finally {
    busy.value = false;
  }
}

async function load() {
  rows.value = await http.get<Media[]>(endpoint);
  if (!group.value) tryAutoOpenFromQuery();
}

let timer: ReturnType<typeof setTimeout> | undefined;
let mounted = true;

async function refreshJob() {
  const state = await http.get<{ Job: Job; Embedded: Record<string, boolean>; Alignment: Alignment | null }>(
    endpoint + "/queue",
  );
  const finished = batch.value && !["running", "stopping"].includes(state.Job.Status);
  const alignmentFinished = alignment.value?.status === "running" && state.Alignment?.status === "done";
  job.value = state.Job;
  embedded.value = state.Embedded;
  alignment.value = state.Alignment;
  if (finished || alignmentFinished) await load();
}

async function poll() {
  try {
    await refreshJob();
  } catch (e) {
    message.value = e instanceof Error ? e.message : "队列读取失败";
  }
  if (mounted) timer = setTimeout(poll, batch.value || alignment.value?.status === "running" ? 1800 : 6500);
}

onBeforeUnmount(() => {
  mounted = false;
  clearTimeout(timer);
});

async function command(Action: string, options: Record<string, unknown> = {}) {
  await run(async () => {
    await http.post(endpoint + "/queue", { Action, ...options });
    await refreshJob();
  });
}

function processMissing(scope: Media[]) {
  const Files = scope
    .filter((row) => chineseStatus(row) === "no" && !embedded.value[row.File] && !embedded.value[row.Group])
    .map((row) => row.File);
  if (Files.length) return command("start", { Group: group.value, Files });
  message.value = "没有需要补齐的集数";
}

function mark(key: string) {
  return command("mark", { Key: key, Enabled: !embedded.value[key] });
}

function search() {
  return run(async () => {
    result.value = undefined;
    importedUrls.value = {};
    result.value = await http.postWithTimeout<Search>(
      endpoint + "/search?file=" + encodeURIComponent(file.value),
      {},
      200000,
    );
  });
}

function importResult(item: SubtitleCandidate) {
  return run(async () => {
    importingUrl.value = item.URL;
    try {
      const saved = await http.post<{ name: string }>(
        endpoint + "/import?file=" + encodeURIComponent(file.value),
        { url: item.URL, name: item.Name, lang: lang.value },
      );
      importedUrls.value = { ...importedUrls.value, [item.URL]: saved.name };
      await load();
      message.value = `已保存到影视目录：${saved.name}`;
    } finally {
      importingUrl.value = "";
    }
  });
}

function upload(e: Event) {
  const input = e.target as HTMLInputElement;
  const f = input.files?.[0];
  if (!f) return;
  input.value = "";
  return run(async () => {
    const form = new FormData();
    form.set("subtitle", f);
    form.set("lang", lang.value);
    await http.form(endpoint + "/save?file=" + encodeURIComponent(file.value), form);
    await load();
    message.value = "字幕已保存";
  });
}

function remove(name: string) {
  if (!confirm("删除本地字幕 " + name + "？")) return;
  return run(async () => {
    await http.del(endpoint, undefined, { file: file.value, name });
    await load();
  });
}

function alignSubtitle(name: string) {
  const target = file.value;
  return run(async () => {
    alignment.value = await http.post<Alignment>(endpoint + "/align?file=" + encodeURIComponent(target), { name });
  });
}

function alignmentMessage(task: Alignment) {
  if (task.status === "running") return "AI 正在分析对白，请稍候。";
  if (task.status === "failed") return task.error || "字幕调轴失败。";
  if (!task.output) return "字幕与对白已基本对齐。";
  const offset = (task.offset_ms ?? 0) / 1000;
  const direction = offset < 0 ? "提前" : "延后";
  return `已${direction} ${Math.abs(offset).toFixed(2)} 秒，另存为 ${task.output}`;
}

onMounted(() => {
  void run(load);
  void poll();
});
</script>

<template>
  <section class="subs-page" :aria-busy="busy">
    <!-- 后台字幕队列条（仅在有任务时显示，无粗左边框） -->
    <aside v-if="job?.Status" class="job-strip" aria-label="字幕后台任务">
      <div class="job-strip__top">
        <span class="job-strip__ico"><SvgIcon name="tasks" :size="16" /></span>
        <div class="job-strip__info">
          <strong>{{ title(job.Group) }}</strong>
          <span>{{ jobLabel }} · {{ job.Current ? base(job.Current) : "需重试 " + Object.keys(job.Failed ?? {}).length + " 项" }}</span>
        </div>
        <b class="job-strip__count">{{ completed }} / {{ job.Files?.length }}</b>
        <div class="job-strip__actions">
          <button v-if="batch" type="button" class="btn btn--secondary btn--sm" :disabled="job.Status === 'stopping'" @click="command('stop')">
            暂停
          </button>
          <button v-if="job.Status === 'paused'" type="button" class="btn btn--primary btn--sm" @click="command('resume')">
            继续
          </button>
          <button
            v-if="!batch && Object.keys(job.Failed ?? {}).length"
            type="button"
            class="btn btn--secondary btn--sm"
            @click="command('retry')"
          >
            重试失败项
          </button>
        </div>
      </div>
      <progress class="job-strip__bar" :value="completed" :max="job.Files?.length || 1" aria-label="字幕处理进度" />
    </aside>

    <fieldset class="subs-fieldset" :disabled="busy">
      <!-- 视图 A：字幕作品库 -->
      <template v-if="!group">
        <header class="subs-head">
          <div class="subs-head__title">
            <h1>字幕管理</h1>
            <span class="count-pill">{{ visible.length }} 部作品</span>
          </div>
          <div class="subs-head__tools">
            <div class="search-box">
              <SvgIcon name="magnifying-glass" :size="14" class="search-box__ico" />
              <input v-model.trim="filter" type="search" aria-label="搜索片名" placeholder="搜索片名..." />
            </div>
            <select v-model="order" class="sort-select" aria-label="排序">
              <option>海报优先</option>
              <option>片名排序</option>
              <option>缺字幕最多</option>
            </select>
            <button type="button" class="btn btn--secondary btn--sm" @click="run(load)">
              <SvgIcon name="rotate-right" :size="14" :class="{ spin: busy }" />
              <span>刷新</span>
            </button>
          </div>
        </header>

        <div class="filter-bar">
          <div class="seg-group" role="group" aria-label="字幕状态筛选">
            <button
              v-for="option in ['全部状态', '缺中文字幕', '有中文字幕', '语言待确认']"
              :key="option"
              type="button"
              class="seg-btn"
              :aria-pressed="statusFilter === option"
              @click="statusFilter = option"
            >
              {{ option }}
            </button>
          </div>
          <div class="seg-group" role="group" aria-label="作品类型筛选">
            <button
              v-for="option in ['全部类型', '电影', '剧集']"
              :key="option"
              type="button"
              class="seg-btn"
              :aria-pressed="typeFilter === option"
              @click="typeFilter = option"
            >
              {{ option }}
            </button>
          </div>
        </div>

        <p v-if="!busy && !visible.length" class="empty-msg">
          {{ rows.length ? "没有符合当前筛选条件的作品" : "本地 STRM 库暂无影视作品" }}
        </p>

        <div v-else class="scrape-wall">
          <button
            v-for="work in cards"
            :key="work.media.Group"
            type="button"
            class="scrape-card"
            @click="select(work.media.Group, work.media.Season ? '' : work.media.File)"
          >
            <div class="scrape-card__poster">
              <span class="scrape-card__placeholder">{{ title(work.media.Group).slice(0, 1) }}</span>
              <img
                v-if="work.media.Poster && !failedImages.has(work.media.Poster)"
                loading="lazy"
                :src="'/api/admin/subtitles/poster?file=' + encodeURIComponent(work.media.Poster)"
                :alt="title(work.media.Group)"
                @error="failedImages.add(work.media.Poster)"
              />
              <span class="sub-badge">外挂 {{ work.count }}</span>
            </div>
            <div class="caption">
              <strong :title="base(work.media.Group)">{{ title(work.media.Group) }}</strong>
              <small>
                {{ work.media.Season ? `剧集 · ${work.episodes} 集` : "电影" }}
                <template v-if="base(work.media.Group).match(/\((\d{4})\)/)?.[1]">
                  · {{ base(work.media.Group).match(/\((\d{4})\)/)?.[1] }}
                </template>
              </small>
              <span
                v-if="work.missing || !work.unknown"
                class="caption__status"
                :class="work.missing ? 'is-missing' : 'is-ok'"
              >
                {{ work.missing ? (work.media.Season ? `缺 ${work.missing} 集中文` : "缺中文字幕") : "已有中文" }}
              </span>
              <span v-else class="caption__status is-warn">语言待确认</span>
            </div>
          </button>
        </div>

        <nav v-if="pages > 1" class="pager" aria-label="分页">
          <button type="button" class="btn btn--secondary btn--sm" :disabled="page <= 1" @click="page--">上一页</button>
          <span>{{ page }} / {{ pages }}</span>
          <button type="button" class="btn btn--secondary btn--sm" :disabled="page >= pages" @click="page++">下一页</button>
        </nav>
      </template>

      <!-- 视图 B：作品详情与分季字幕工作台 -->
      <template v-else>
        <section class="work-detail">
          <button type="button" class="back-btn" @click="backToWall">
            <SvgIcon name="chevron-left" :size="13" />
            <span>返回字幕列表</span>
          </button>

          <header class="work-banner">
            <div class="work-banner__poster">
              <img
                v-if="poster"
                :src="'/api/admin/subtitles/poster?file=' + encodeURIComponent(poster)"
                :alt="title(group)"
              />
              <span v-else>{{ title(group).slice(0, 1) }}</span>
            </div>

            <div class="work-banner__body">
              <div class="work-banner__title-row">
                <h2>{{ title(group) }}</h2>
                <span class="type-chip">{{ isSeries ? "剧集" : "电影" }}</span>
                <span v-if="embedded[group]" class="type-chip is-embedded">已标记内封</span>
              </div>
              <p class="work-banner__stats">
                共 <strong>{{ episodes.length }}</strong> 项 ·
                <span :class="pendingEpisodes.length ? 'text-warn' : 'text-ok'">
                  {{ pendingEpisodes.length ? `${pendingEpisodes.length} 项待补中文` : "已全部覆盖中文字幕" }}
                </span>
              </p>
              <div class="work-banner__actions">
                <button
                  type="button"
                  class="btn btn--primary btn--md"
                  :disabled="batch || !pendingEpisodes.length"
                  @click="processMissing(episodes)"
                >
                  <SvgIcon name="magnifying-glass" :size="14" />
                  <span>自动补中文字幕{{ isSeries ? " · 整剧" : "" }}</span>
                </button>
                <button type="button" class="btn btn--secondary btn--md" @click="mark(group)">
                  {{ embedded[group] ? "取消作品内封标记" : "整部使用内封字幕" }}
                </button>
              </div>
            </div>
          </header>

          <!-- 分季胶囊标签栏（替代原生下拉框） -->
          <div v-if="isSeries" class="season-bar">
            <div class="seg-group season-pills" role="tablist" aria-label="选择季">
              <button
                type="button"
                role="tab"
                class="seg-btn"
                :aria-pressed="seasonTab === ''"
                @click="seasonTab = ''"
              >
                全部季 ({{ episodes.length }})
              </button>
              <button
                v-for="season in seasons"
                :key="season"
                type="button"
                role="tab"
                class="seg-btn"
                :aria-pressed="seasonTab === season"
                @click="seasonTab = season"
              >
                <span>{{ season }}</span>
                <span v-if="seasonMissingCount(season)" class="season-dot">{{ seasonMissingCount(season) }}</span>
              </button>
            </div>
            <button
              v-if="seasonTab"
              type="button"
              class="btn btn--secondary btn--sm"
              :disabled="batch || !!embedded[group] || !seasonPendingCount"
              @click="processMissing(selectedEpisodes)"
            >
              自动补本季 ({{ seasonPendingCount }})
            </button>
          </div>

          <!-- 桌面双栏：左剧集清单 / 右吸顶单集字幕操作面板 -->
          <div class="work-split" :class="{ 'work-split--single': !isSeries }">
            <div v-if="isSeries" class="ep-list" role="listbox" aria-label="分集列表">
              <button
                v-for="ep in selectedEpisodes"
                :key="ep.File"
                type="button"
                role="option"
                class="ep-row"
                :aria-selected="ep.File === file"
                :class="{ 'is-selected': ep.File === file }"
                @click="openEpisode(ep)"
              >
                <span class="ep-row__code">{{ episodeCode(ep) }}</span>
                <span class="ep-row__status" :class="`is-${episodeStateTone(ep)}`">
                  <span class="ep-dot" />
                  <span>{{ embedded[group] || embedded[ep.File] ? "已标记内封" : languageLabel(ep) }}</span>
                </span>
                <span class="ep-row__count">外挂 {{ ep.Subtitles.length }}</span>
                <span v-if="outcomes[ep.File]" class="ep-row__outcome">{{ outcomes[ep.File] }}</span>
              </button>
            </div>

            <article v-if="current" ref="focusFile" class="inspector" tabindex="-1">
              <div class="inspector__head">
                <div>
                  <h3>{{ isSeries ? episodeCode(current) : "本地字幕文件" }}</h3>
                  <p class="inspector__path">{{ base(file) }}</p>
                </div>
                <button v-if="file !== group" type="button" class="btn btn--secondary btn--sm" @click="mark(file)">
                  {{ embedded[file] ? "取消内封" : "标记内封" }}
                </button>
              </div>

              <div class="inspector__section">
                <div class="inspector__label">
                  <span>已有外挂字幕 ({{ current.Subtitles.length }})</span>
                  <span class="inspector__badge" :class="`is-${episodeStateTone(current)}`">
                    {{ embedded[group] || embedded[current.File] ? "已标记内封" : languageLabel(current) }}
                  </span>
                </div>
                <div v-if="current.Subtitles.length" class="sub-list">
                  <div v-for="name in current.Subtitles" :key="name" class="sub-item">
                    <span class="sub-item__name" :title="name">{{ name }}</span>
                    <button
                      v-if="!/^(?:\d+\.)?ai-sync(?:\.|$)/i.test(name.slice(base(file).length + 1))"
                      type="button"
                      class="btn btn--secondary btn--sm"
                      :disabled="busy || alignment?.status === 'running'"
                      @click="alignSubtitle(name)"
                    >
                      AI 调轴
                    </button>
                    <button type="button" class="sub-item__del" @click="remove(name)">删除</button>
                  </div>
                </div>
                <p v-else class="inspector__empty">当前没有本地外挂字幕。</p>
                <p v-if="alignment?.file === current.File" class="inspector__empty" role="status">
                  {{ alignmentMessage(alignment) }}
                </p>
                <p v-else-if="alignment?.status === 'running'" class="inspector__empty" role="status">
                  正在为 {{ title(alignment.file) }} 调轴。
                </p>
              </div>

              <div class="inspector__section">
                <div class="inspector__label"><span>搜索或导入字幕</span></div>
                <div class="inspector__controls">
                  <button type="button" class="btn btn--primary btn--sm" @click="search">
                    <SvgIcon name="magnifying-glass" :size="14" />
                    <span>查找中文字幕</span>
                  </button>
                  <select v-model="lang" class="lang-select" aria-label="导入语言">
                    <option value="zh">中文</option>
                    <option value="en">英语</option>
                    <option value="und">其他语言</option>
                  </select>
                  <label class="btn btn--secondary btn--sm upload-btn">
                    <SvgIcon name="upload" :size="14" />
                    <span>上传文件</span>
                    <input type="file" aria-label="导入字幕文件" accept=".ass,.ssa,.srt,.vtt" @change="upload" />
                  </label>
                </div>
              </div>

              <div v-if="result" class="inspector__section search-results">
                <p class="search-results__summary">
                  {{ result.ai ? "已启用 AI 别名重查 · " : "" }}找到 {{ result.items.length }} 条候选
                  <template v-if="result.items.some((item) => item.PageOnly)">
                    · 来源页下载后可用上方「上传文件」导入
                  </template>
                  <template v-if="result.note">（{{ result.note }}）</template>
                </p>
                <div v-if="result.items.length" class="result-list">
                  <div v-for="item in result.items" :key="item.URL" class="result-item" :class="{ 'is-saved': Boolean(importedUrls[item.URL]) }">
                    <a v-if="item.PageOnly" class="result-item__save result-item__source" :href="item.URL" target="_blank" rel="noreferrer">
                      <span class="result-item__meta">
                        <strong>{{ item.Name || item.Title }}</strong>
                        <small>{{ item.Source }} · {{ item.Language }}</small>
                      </span>
                      <span class="result-item__action">打开来源</span>
                    </a>
                    <button
                      v-else
                      type="button"
                      class="result-item__save"
                      :disabled="busy"
                      @click="importResult(item)"
                    >
                      <span class="result-item__meta">
                        <strong>{{ item.Title }}</strong>
                        <small>{{ item.Source }} · {{ item.Language }}<template v-if="item.Name"> · {{ item.Name }}</template></small>
                      </span>
                      <span class="result-item__action" :class="{ 'is-saved': Boolean(importedUrls[item.URL]) }">
                        <SvgIcon :name="importedUrls[item.URL] ? 'check' : 'folder'" :size="12" />
                        <span>
                          {{
                            importingUrl === item.URL
                              ? "保存中..."
                              : importedUrls[item.URL]
                                ? "已存目录"
                                : "存到目录"
                          }}
                        </span>
                      </span>
                    </button>
                    <a
                      v-if="!item.PageOnly"
                      class="result-item__dl"
                      :href="item.URL"
                      target="_blank"
                      rel="noreferrer"
                      title="下载到本地"
                      aria-label="下载到本地"
                    >
                      <SvgIcon name="download" :size="13" />
                    </a>
                  </div>
                </div>
              </div>

              <p v-if="!isSeries && outcomes[file]" class="outcome-note">{{ outcomes[file] }}</p>
            </article>
          </div>
        </section>
      </template>
    </fieldset>

    <p v-if="busy || message" class="status-toast" role="status">{{ busy ? "正在处理..." : message }}</p>
  </section>
</template>

<style scoped src="./poster-wall.css"></style>
<style scoped>
.subs-page {
  max-width: 1320px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.subs-fieldset {
  border: 0;
  margin: 0;
  padding: 0;
  min-width: 0;
}

/* 后台任务条 */
.job-strip {
  padding: 14px 18px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
}

.job-strip__top {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.job-strip__ico {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--brand);
  flex: none;
}

.job-strip__info {
  min-width: 0;
  flex: 1;
  display: grid;
  gap: 2px;
}

.job-strip__info strong {
  font-size: 14px;
  color: var(--text);
}

.job-strip__info span {
  font-size: 12.5px;
  color: var(--text-muted);
  overflow-wrap: anywhere;
}

.job-strip__count {
  font-size: 13.5px;
  font-variant-numeric: tabular-nums;
  color: var(--text);
}

.job-strip__actions {
  display: flex;
  gap: 6px;
}

.job-strip__bar {
  display: block;
  width: 100%;
  height: 5px;
  margin-top: 10px;
  accent-color: var(--brand);
}

/* 列表页头与筛选 */
.subs-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 14px;
}

.subs-head__title {
  display: flex;
  align-items: center;
  gap: 10px;
}

.subs-head h1 {
  margin: 0;
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.025em;
}

.count-pill {
  padding: 3px 10px;
  border-radius: var(--radius-pill);
  font-size: 12px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  background: var(--surface);
  border: 1px solid var(--border);
  color: var(--text-muted);
}

.subs-head__tools {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.search-box {
  position: relative;
  display: flex;
  align-items: center;
}

.search-box__ico {
  position: absolute;
  left: 11px;
  color: var(--text-muted);
  pointer-events: none;
}

.search-box input {
  width: 196px;
  padding: 7px 12px 7px 32px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  font-size: 13.5px;
}

.sort-select,
.lang-select {
  padding: 7px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  font-size: 13px;
}

.filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 18px;
}

.seg-group {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-md);
  background: var(--surface-sunken);
  border: 1px solid var(--border);
  flex-wrap: wrap;
}

.seg-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  padding: 6px 12px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease, box-shadow 0.15s ease;
}

.seg-btn:hover {
  color: var(--text);
}

.seg-btn[aria-pressed="true"] {
  background: var(--surface);
  color: var(--text);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(24, 24, 27, 0.08);
}

.subs-page .scrape-card {
  padding: 0;
  text-align: left;
  cursor: pointer;
}

.scrape-card__poster img {
  position: absolute;
  inset: 0;
}

.sub-badge {
  position: absolute;
  top: 8px;
  right: 8px;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  background: rgba(24, 24, 27, 0.72);
  backdrop-filter: blur(6px);
  color: #ffffff;
}

.caption {
  display: grid;
  gap: 2px;
  padding: 9px 2px 0;
}

.caption strong {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.caption small {
  font-size: 12px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.caption__status {
  font-size: 12px;
  font-weight: 600;
}

.caption__status.is-ok {
  color: var(--success);
}

.caption__status.is-missing {
  color: var(--warning);
}

.caption__status.is-warn {
  color: var(--text-muted);
}

.empty-msg {
  padding: 44px 16px;
  text-align: center;
  color: var(--text-muted);
  background: var(--surface);
  border: 1px dashed var(--border);
  border-radius: var(--radius-lg);
}

.pager {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  margin-top: 20px;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  color: var(--text-muted);
}

/* 作品详情页 */
.work-detail {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.back-btn {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  font-size: 13.5px;
  font-weight: 600;
  cursor: pointer;
  transition: color 0.15s ease, background 0.15s ease;
}

.back-btn:hover {
  color: var(--text);
  background: var(--surface-sunken);
}

.work-banner {
  display: flex;
  align-items: center;
  gap: 22px;
  padding: 20px 24px;
  background: var(--glass-surface-strong, var(--surface));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid var(--glass-border, var(--border));
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-card);
}

.work-banner__poster {
  width: 96px;
  aspect-ratio: 2 / 3;
  flex: none;
  border-radius: 10px;
  overflow: hidden;
  border: 1px solid var(--border);
  background: var(--surface-sunken);
  display: grid;
  place-items: center;
  font-size: 28px;
  font-weight: 700;
  color: var(--text-muted);
}

.work-banner__poster img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.work-banner__body {
  min-width: 0;
  flex: 1;
}

.work-banner__title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.work-banner__title-row h2 {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.025em;
}

.type-chip {
  padding: 2px 9px;
  border-radius: var(--radius-pill);
  font-size: 12px;
  font-weight: 600;
  background: var(--surface-sunken);
  color: var(--text-regular);
}

.type-chip.is-embedded {
  background: var(--accent-soft);
  color: var(--brand);
}

.work-banner__stats {
  margin: 6px 0 14px;
  font-size: 13.5px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.text-ok {
  color: var(--success);
  font-weight: 600;
}

.text-warn {
  color: var(--warning);
  font-weight: 600;
}

.work-banner__actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.season-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.season-dot {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  background: var(--warning-soft);
  color: var(--warning);
}

/* 双栏主从结构 */
.work-split {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) minmax(340px, 0.9fr);
  gap: 16px;
  align-items: start;
}

.work-split--single {
  grid-template-columns: minmax(0, 1fr);
}

.ep-list {
  display: grid;
  gap: 6px;
  padding: 12px;
  background: var(--glass-surface-strong, var(--surface));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid var(--glass-border, var(--border));
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-card);
  max-height: 68vh;
  overflow-y: auto;
}

.ep-row {
  display: grid;
  grid-template-columns: 84px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid transparent;
  border-radius: 10px;
  background: transparent;
  text-align: left;
  cursor: pointer;
  transition: background 0.14s ease, border-color 0.14s ease;
}

.ep-row:hover {
  background: var(--surface-muted);
}

.ep-row.is-selected {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--brand) 38%, var(--border));
}

.ep-row__code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 700;
  color: var(--text);
}

.ep-row__status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--text-muted);
}

.ep-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--text-muted);
}

.ep-row__status.is-ok {
  color: var(--success);
}
.ep-row__status.is-ok .ep-dot {
  background: var(--success);
}

.ep-row__status.is-missing {
  color: var(--warning);
}
.ep-row__status.is-missing .ep-dot {
  background: var(--warning);
}

.ep-row__status.is-embedded {
  color: var(--brand);
}
.ep-row__status.is-embedded .ep-dot {
  background: var(--brand);
}

.ep-row__count {
  font-size: 12px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.ep-row__outcome {
  grid-column: 1 / -1;
  font-size: 12px;
  color: var(--accent-text);
}

/* 右侧吸顶单集检查器 */
.inspector {
  position: sticky;
  top: 16px;
  padding: 20px;
  background: var(--glass-surface-strong, var(--surface));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid var(--glass-border, var(--border));
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-card);
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.inspector__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border-soft);
}

.inspector__head h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.inspector__path {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--text-muted);
  overflow-wrap: anywhere;
}

.inspector__section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.inspector__label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text-muted);
}

.inspector__badge {
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  font-size: 11.5px;
  background: var(--surface-sunken);
  color: var(--text-regular);
}

.inspector__badge.is-ok {
  background: var(--success-soft);
  color: var(--success);
}

.inspector__badge.is-missing {
  background: var(--warning-soft);
  color: var(--warning);
}

.inspector__badge.is-embedded {
  background: var(--accent-soft);
  color: var(--brand);
}

.sub-list {
  display: grid;
  gap: 6px;
}

.sub-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 9px;
  background: var(--surface-muted);
  border: 1px solid var(--border-soft);
  font-size: 12.5px;
}

.sub-item__name {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--text-regular);
}

.sub-item__del {
  flex: none;
  border: 0;
  background: transparent;
  color: var(--danger);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.inspector__empty {
  margin: 0;
  font-size: 13px;
  color: var(--text-muted);
}

.inspector__controls {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.upload-btn {
  position: relative;
  overflow: hidden;
}

.upload-btn input {
  position: absolute;
  inset: 0;
  opacity: 0;
  cursor: pointer;
}

.search-results__summary {
  margin: 0;
  font-size: 12.5px;
  color: var(--text-muted);
}

.result-list {
  display: grid;
  gap: 6px;
  max-height: 240px;
  overflow-y: auto;
}

.result-item {
  display: flex;
  align-items: stretch;
  border-radius: 9px;
  border: 1px solid var(--border-soft);
  background: var(--surface-muted);
  overflow: hidden;
  transition: border-color 0.14s ease, background 0.14s ease;
}

.result-item:hover {
  border-color: var(--brand);
  background: var(--accent-soft);
}

.result-item.is-saved {
  border-color: var(--success);
}

.result-item__save {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 9px 11px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.result-item__save:disabled {
  cursor: wait;
  opacity: 0.72;
}

.result-item__source {
  text-decoration: none;
}

.result-item__meta {
  min-width: 0;
  display: grid;
  gap: 2px;
}

.result-item__meta strong {
  font-size: 13px;
  color: var(--text);
  overflow-wrap: anywhere;
}

.result-item__meta small {
  font-size: 12px;
  color: var(--text-muted);
  overflow-wrap: anywhere;
}

.result-item__action {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 8px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--brand);
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
}

.result-item__action.is-saved {
  background: var(--success-soft);
  color: var(--success);
}

.result-item__dl {
  flex: none;
  display: grid;
  place-items: center;
  width: 34px;
  border-left: 1px solid var(--border-soft);
  color: var(--text-muted);
  text-decoration: none;
  transition: color 0.14s ease, background 0.14s ease;
}

.result-item__dl:hover {
  color: var(--brand);
  background: var(--surface);
}

.outcome-note {
  margin: 0;
  font-size: 12.5px;
  color: var(--accent-text);
}

.status-toast {
  margin: 0;
  padding: 10px 14px;
  border-radius: var(--radius-md);
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 13px;
  color: var(--text-regular);
}

@media (max-width: 960px) {
  .work-split {
    grid-template-columns: 1fr;
  }

  .inspector {
    position: static;
    order: -1;
  }

  .ep-list {
    max-height: 280px;
  }
}

@media (max-width: 600px) {
  .subs-head__tools {
    width: 100%;
  }

  .search-box {
    flex: 1;
  }

  .search-box input {
    width: 100%;
  }

  .scrape-wall {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px 12px;
  }

  .work-banner {
    padding: 16px;
    gap: 14px;
    align-items: flex-start;
  }

  .work-banner__poster {
    width: 72px;
  }
}
</style>
