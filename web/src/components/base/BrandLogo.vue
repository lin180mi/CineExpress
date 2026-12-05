<script setup lang="ts">
import { computed, useId } from "vue";

const props = withDefaults(
  defineProps<{
    size?: "sm" | "md" | "lg";
    showName?: boolean;
    tone?: "auto" | "light";
    subtitle?: string;
  }>(),
  {
    size: "sm",
    showName: true,
    tone: "auto",
    subtitle: "",
  },
);

const uid = useId().replace(/[^a-zA-Z0-9_-]/g, "");
const gradId = computed(() => `cx-bg-${uid}`);
const sheenId = computed(() => `cx-sheen-${uid}`);
const clipId = computed(() => `cx-clip-${uid}`);
</script>

<template>
  <span class="cx-brand" :class="[`cx-brand--${size}`, `cx-brand--${tone}`]">
    <span class="cx-mark" aria-hidden="true">
      <svg viewBox="0 0 40 40" fill="none" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient :id="gradId" x1="4" y1="3" x2="36" y2="38" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stop-color="#3b82f6" />
            <stop offset="52%" stop-color="#2563eb" />
            <stop offset="100%" stop-color="#1d4ed8" />
          </linearGradient>
          <linearGradient :id="sheenId" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#ffffff" stop-opacity="0" />
            <stop offset="48%" stop-color="#ffffff" stop-opacity="0.34" />
            <stop offset="100%" stop-color="#ffffff" stop-opacity="0" />
          </linearGradient>
          <clipPath :id="clipId">
            <rect x="2" y="2" width="36" height="36" rx="10.5" />
          </clipPath>
        </defs>

        <!-- 圆角底座 -->
        <rect x="2" y="2" width="36" height="36" rx="10.5" :fill="`url(#${gradId})`" />
        <rect x="2.6" y="2.6" width="34.8" height="34.8" rx="9.9" stroke="#ffffff" stroke-opacity="0.22" stroke-width="1.2" />

        <!-- 流动扫光 -->
        <g :clip-path="`url(#${clipId})`">
          <rect class="cx-sheen" x="-26" y="-8" width="16" height="56" transform="rotate(24 0 20)" :fill="`url(#${sheenId})`" />
        </g>

        <!-- 快递速度流线（三道交错脉冲） -->
        <line class="cx-trail cx-trail--1" x1="7.5" y1="13.5" x2="15.5" y2="13.5" stroke="#bfdbfe" stroke-width="2.3" stroke-linecap="round" />
        <line class="cx-trail cx-trail--2" x1="6" y1="20" x2="16.5" y2="20" stroke="#ffffff" stroke-width="2.5" stroke-linecap="round" />
        <line class="cx-trail cx-trail--3" x1="8.5" y1="26.5" x2="15.5" y2="26.5" stroke="#93c5fd" stroke-width="2.3" stroke-linecap="round" />

        <!-- 影视速递核心：前倾快进播放帧徽标 -->
        <g class="cx-emblem">
          <path
            d="M19.2 11.4C19.2 10.35 20.34 9.72 21.22 10.28L31.48 16.84C32.72 17.63 33.4 18.8 33.4 20C33.4 21.2 32.72 22.37 31.48 23.16L21.22 29.72C20.34 30.28 19.2 29.65 19.2 28.6V11.4Z"
            fill="#ffffff"
          />
          <!-- 胶片齿孔细节，强化影视辨识度 -->
          <rect x="21.4" y="14.7" width="2.1" height="2.4" rx="0.7" fill="#2563eb" fill-opacity="0.88" />
          <rect x="21.4" y="18.8" width="2.1" height="2.4" rx="0.7" fill="#2563eb" fill-opacity="0.88" />
          <rect x="21.4" y="22.9" width="2.1" height="2.4" rx="0.7" fill="#2563eb" fill-opacity="0.88" />
        </g>
      </svg>
    </span>

    <span v-if="showName" class="cx-wordmark">
      <span class="cx-name">
        <span class="cx-name__main">Cine</span><span class="cx-name__accent">Express</span>
      </span>
      <span v-if="subtitle" class="cx-sub">{{ subtitle }}</span>
    </span>
  </span>
</template>

<style scoped>
.cx-brand {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  user-select: none;
}

.cx-mark {
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 10px;
  filter: drop-shadow(0 3px 8px rgba(37, 99, 235, 0.28));
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1), filter 0.24s ease;
}

.cx-mark svg {
  display: block;
  width: 100%;
  height: 100%;
}

.cx-brand--sm .cx-mark {
  width: 32px;
  height: 32px;
}

.cx-brand--md .cx-mark {
  width: 38px;
  height: 38px;
}

.cx-brand--lg .cx-mark {
  width: 48px;
  height: 48px;
}

.cx-wordmark {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.15;
}

.cx-name {
  font-weight: 800;
  letter-spacing: -0.03em;
  white-space: nowrap;
}

.cx-brand--sm .cx-name {
  font-size: 16px;
}

.cx-brand--md .cx-name {
  font-size: 19px;
}

.cx-brand--lg .cx-name {
  font-size: 24px;
}

.cx-brand--auto .cx-name__main {
  color: var(--admin-sidebar-text, var(--text));
}

.cx-brand--auto .cx-name__accent {
  color: var(--brand);
}

.cx-brand--light .cx-name__main {
  color: #ffffff;
}

.cx-brand--light .cx-name__accent {
  color: #93c5fd;
}

.cx-sub {
  margin-top: 2px;
  font-size: 11.5px;
  font-weight: 500;
  letter-spacing: 0.08em;
  opacity: 0.72;
}

.cx-brand--auto .cx-sub {
  color: var(--text-muted);
}

.cx-brand--light .cx-sub {
  color: #dbeafe;
}

/* 动态效果：快递流线脉冲 + 播放徽标微漂浮 + 扫光 */
.cx-trail {
  stroke-dasharray: 12 10;
  animation: cx-stream 2.2s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}

.cx-trail--1 {
  animation-delay: 0s;
}

.cx-trail--2 {
  animation-delay: 0.22s;
}

.cx-trail--3 {
  animation-delay: 0.44s;
}

.cx-emblem {
  transform-box: fill-box;
  transform-origin: center;
  animation: cx-glide 2.8s ease-in-out infinite;
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}

.cx-sheen {
  animation: cx-sheen-sweep 4.6s ease-in-out infinite;
}

/* 悬停加速反馈 */
.cx-brand:hover .cx-mark,
:is(button, a):hover > .cx-brand .cx-mark {
  transform: scale(1.06);
  filter: drop-shadow(0 5px 14px rgba(37, 99, 235, 0.42));
}

.cx-brand:hover .cx-emblem,
:is(button, a):hover > .cx-brand .cx-emblem {
  animation: none;
  transform: translateX(1.8px) scale(1.06);
}

.cx-brand:hover .cx-trail,
:is(button, a):hover > .cx-brand .cx-trail {
  animation-duration: 0.85s;
}

@keyframes cx-stream {
  0% {
    stroke-dashoffset: 22;
    opacity: 0.35;
  }
  45% {
    opacity: 1;
  }
  100% {
    stroke-dashoffset: 0;
    opacity: 0.45;
  }
}

@keyframes cx-glide {
  0%,
  100% {
    transform: translateX(0);
  }
  50% {
    transform: translateX(1.15px);
  }
}

@keyframes cx-sheen-sweep {
  0%,
  68% {
    transform: translateX(-12px) rotate(24deg);
    opacity: 0;
  }
  78% {
    opacity: 1;
  }
  94%,
  100% {
    transform: translateX(74px) rotate(24deg);
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .cx-trail,
  .cx-emblem,
  .cx-sheen {
    animation: none;
    stroke-dasharray: none;
  }
  .cx-sheen {
    opacity: 0;
  }
  .cx-mark,
  .cx-emblem {
    transition: none;
  }
}
</style>
