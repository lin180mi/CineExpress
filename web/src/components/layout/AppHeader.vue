<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { logout } from "@/api/auth";
import { useAuthStore } from "@/stores/auth";
import { toast } from "@/composables/useToast";
import SvgIcon from "@/components/icons/SvgIcon.vue";
import BrandLogo from "@/components/base/BrandLogo.vue";

const auth = useAuthStore();
const loggedIn = computed(() => auth.sessionAdmin);
const loggingOut = ref(false);

async function handleLogout() {
  if (loggingOut.value) return;
  loggingOut.value = true;
  try {
    await logout();
  } catch {
    /* 即使接口失败也清本地状态 */
  }
  auth.clear();
  toast.success("已退出登录");
  loggingOut.value = false;
}

onMounted(async () => {
  if (!auth.loaded) {
    await auth.load();
  }
});
</script>

<template>
  <header class="header">
    <div class="header__inner container">
      <RouterLink to="/" class="header__brand" aria-label="CineExpress 首页">
        <BrandLogo size="sm" tone="auto" />
      </RouterLink>

      <nav class="header__nav" aria-label="快捷入口">
        <RouterLink v-if="!loggedIn" to="/login" class="header-cta">
          <SvgIcon name="hand-sign-in" :size="15" />
          <span>登录后台</span>
        </RouterLink>

        <template v-else>
          <RouterLink to="/admin" class="header-cta">
            <span>进入影视库</span>
            <SvgIcon name="chevron-right" :size="12" />
          </RouterLink>
          <button
            type="button"
            class="header-logout"
            title="退出登录"
            aria-label="退出登录"
            :disabled="loggingOut"
            @click="handleLogout"
          >
            <SvgIcon name="hand-sign-out" :size="15" />
          </button>
        </template>
      </nav>
    </div>
  </header>
</template>

<style scoped>
.header {
  position: sticky;
  top: 0;
  z-index: 100;
  height: 60px;
  min-height: 60px;
  box-sizing: border-box;
  background: var(--glass-surface-strong, rgba(255, 255, 255, 0.88));
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border-bottom: 1px solid var(--glass-border, var(--border));
}

.header__inner {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.header__brand {
  display: inline-flex;
  align-items: center;
  text-decoration: none;
  border-radius: var(--radius-sm);
  padding: 4px 6px;
  margin-left: -6px;
  transition: background 0.16s ease;
}

.header__brand:hover {
  background: var(--surface-sunken);
}

.header__nav {
  display: flex;
  align-items: center;
  gap: 8px;
}

.header-cta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 14px;
  border-radius: var(--radius-pill);
  background: var(--brand);
  color: #ffffff;
  font-size: 13px;
  font-weight: 600;
  text-decoration: none;
  white-space: nowrap;
  transition: background 0.16s ease, transform 0.14s var(--ease-spring, ease);
}

.header-cta:hover {
  background: var(--brand-strong);
}

.header-cta:active {
  transform: scale(0.98);
}

.header-logout {
  width: 34px;
  height: 34px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--border);
  border-radius: var(--radius-pill);
  background: var(--surface);
  color: var(--text-muted);
  cursor: pointer;
  transition: color 0.16s ease, border-color 0.16s ease, background 0.16s ease;
}

.header-logout:hover:not(:disabled) {
  color: var(--text);
  border-color: var(--text-muted);
  background: var(--surface-sunken);
}

.header-logout:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

@media (prefers-reduced-motion: reduce) {
  .header-cta {
    transition: background 0.16s ease;
  }
  .header-cta:active {
    transform: none;
  }
}
</style>
