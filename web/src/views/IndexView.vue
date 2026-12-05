<script setup lang="ts">
import AppHeader from "@/components/layout/AppHeader.vue";
import AppFooter from "@/components/layout/AppFooter.vue";
import FileBrowser from "@/components/file/FileBrowser.vue";
</script>

<template>
  <div class="page">
    <AppHeader />
    <main class="page__main">
      <div class="container">
        <header class="browser-heading">
          <h1>文件浏览</h1>
        </header>
        <FileBrowser />
      </div>
    </main>
    <AppFooter />
  </div>
</template>

<style scoped>
.page {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
}

.page__main {
  flex: 1;
  background: transparent;
  padding-bottom: 72px;
}

.browser-heading {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  padding: 20px 0 4px;
}

.browser-heading h1 {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.025em;
  color: var(--text);
}

@media (max-width: 768px) {
  .browser-heading {
    padding: 14px 0 2px;
  }

  .browser-heading h1 {
    font-size: 19px;
  }
}
</style>
