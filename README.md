# CineExpress（影视快递站）

> [!NOTE]
> 本项目为基于开源项目 **[LitePan](https://github.com/Ponphil/LitePan)**（`v0.5.7-beta`）的二次开发版本，聚焦个人自托管影视库的整理入库、字幕补齐、STRM 刮削与 Emby/Jellyfin 直连加速体验。  
> 遵循上游 **PolyForm Noncommercial License 1.0.0** 协议（`Required Notice: Copyright LitePan Authors (2026)`），仅供个人学习与非商业使用，**禁止商用**。

---

## 主要二改特性

- **清爽浅蓝玻璃风界面与品牌重塑**：全新 Ice Blue Glass 视觉体系（支持浅色/暗色双模式）、动态 SVG `CineExpress` 品牌 Logo、聚焦影视工作流的导航架构（影视主页、海报墙、字幕管理、整理与入库、网盘账号，其余高级功能折叠收起）。
- **外挂字幕库管理（多源检索 + 服务端直存 + AI 调轴）**：
  - 扫描本地 STRM 媒体库，按作品与季聚合展示中文外挂字幕覆盖状态，支持内封标记。
  - 聚合多源中文字幕检索（OpenSubtitles、射手网(伪) `assrt.net`、SubHD 及 AI 别名兜底），支持压缩包自动解压与编码转 UTF-8；点击候选由**服务端直接拉取并写入对应影视目录**（同名自动顺延 `.2.zh.srt`，不覆盖已有字幕），同时也支持本地上传与下载。
  - 内置 **AI 字幕调轴**（基于 FFmpeg + Silero VAD 对白采样相关性对齐），一键自动修正音画字幕偏移并另存为对齐副本。
  - 支持后台队列批量自动补齐、暂停、恢复与失败项重试。
- **目录整理与自动联动增强**：
  - 整理任务完成后自动触发后续 STRM 生成、刮削与 Emby/Jellyfin 媒体库刷新，支持失败步骤重试与配置版本并发保护。
  - 支持分类规则按 `genre_ids` / `origin_country` 匹配与并发安全更新。
  - 支持 115 生活事件（删除/移动）增量监听以触发 STRM 对账同步。
- **STRM 刮削与 Emby / Jellyfin 播放加速**：
  - 完整继承上游多网盘聚合、WebDAV/FUSE 挂载、跨盘传输、STRM 生成刮削、Emby/Jellyfin 反代与 302 直链起播加速能力。
  - 保留通用编号目录刮削框架（默认关闭，需按需通过环境变量 `LITEPAN_CATALOG_FOLDER` 指定目录名启用）。

更多界面与交互设计说明见 [DESIGN.md](./DESIGN.md)。

---

## 快速部署（Docker Compose）

### 1. 自行构建镜像

```bash
git clone https://github.com/lin180mi/CineExpress.git
cd CineExpress
docker build -t cineexpress:local .
```

### 2. 启动容器

创建 `docker-compose.yml`：

```yaml
services:
  cineexpress:
    image: cineexpress:local
    container_name: cineexpress
    restart: unless-stopped
    ports:
      - "5211:5211"
      # 若启用 Emby/Jellyfin 反代起播加速，可映射对应端口，例如：
      # - "18097:18097"
    environment:
      TZ: Asia/Shanghai
      # 可选：启用通用编号目录刮削时指定目录名（留空则不启用）
      # LITEPAN_CATALOG_FOLDER: ""
    volumes:
      - ./data:/app/data
      - ./strm:/app/strm
      - ./mounts:/app/mounts
    security_opt:
      - no-new-privileges:true
```

启动服务：

```bash
docker compose up -d
```

打开 `http://<你的服务器IP>:5211` 即可进入（首次启动的默认管理员账号/密码沿用 LitePan 初始化机制，登录后请及时修改密码）。

---

## 致谢与协议

- **上游项目**：[Ponphil/LitePan](https://github.com/Ponphil/LitePan)
- **外部贡献致谢**：[ACKNOWLEDGEMENTS.md](./ACKNOWLEDGEMENTS.md)
- **第三方依赖声明**：[THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md)
- **开源协议**：[PolyForm Noncommercial 1.0.0](./LICENSE) — 个人学习与非商业使用，**禁止商用**。请遵守各网盘服务条款与当地法规。
