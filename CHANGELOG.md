# Changelog

Denova 仅在此记录用户可感知的重大功能、重要不兼容或数据变更、安全更新，以及影响核心流程的关键修复。内部重构、测试调整、文案修改和细节级 UI 优化不再逐项列出，完整记录可查看 [Git history](https://github.com/alfredxw/denova/commits/master)。

Denova records only major user-visible features, important compatibility or data changes, security updates, and fixes affecting core workflows. Internal refactors, test changes, copy edits, and minor UI polish are omitted; see the [Git history](https://github.com/alfredxw/denova/commits/master) for full details.

`Unreleased` 以最近一个已发布版本（当前为 v0.9.0）为比较基线，只描述升级用户最终可感知的净变化；内部接口、实现重构和 v0.5.1 后从未发布的中间格式不计入。

`Unreleased` compares against the latest release (currently v0.9.0) and describes only the final user-visible delta. Internal APIs, implementation refactors, and intermediate formats never released after v0.5.1 are excluded.

格式参考 [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)。

## [v0.9.0] - 2026-12-10

### Brief / 简要说明

#### 中文

- 合并上游 `v0.9.0` 更新：
  - 新增资料实体透视（Lore Lens）：在写作编辑器与游戏正文中非破坏式高亮资料条目，支持悬停或点击速览卡片、可选关键词别名匹配与划词快速新建资料。
  - 新增行内 AI 改写浮层：在写作、资料库和游戏正文中选中文本即可流式改写并对比采纳。
  - 新增统一命令面板（`⌘K` / `Ctrl+K`）：跨写作、资料库、游戏与全局页面快速搜索、跳转和执行命令，支持最近访问排序。
  - 写作工作台新增并排参考分屏，可对照查看章节、大纲与资料条目；支持在任意章节上/下方插入章节、删除自动顺延编号与手动重新编号（支持全书连续/分卷编号切换与自动备份），并支持按卷、章和大纲范围导出 TXT。
  - 统一版本快照、Agent 回合检查点与批注审阅：每轮文件改动直接绑定至对话审阅卡片并支持按轮/按文件撤销（移除独立重做按钮），升级打开 `v0.8.0` 数据时自动备份并迁移待处理批注；新增提示词缓存写入 token 统计与流式中断恢复加固。
  - 修复 Gemini 原生协议多轮工具调用重放空分片导致 HTTP 400、Native 开启 Goal 后无法发送消息或检查上下文、Native 游戏跨协议重复重放与旧 `provider-continuation` 残留（自动备份并迁移 `v0.8.0` 故事日志），并保留本仓库 Antigravity CLI 隔离 `HOME` 1× 计费与持久化 MCP 桥接绑定。
- 精简为纯自构建多架构 Docker 镜像仓库：移除非 Docker 平台产物与上游自动镜像工作流，禁用容器内宿主机二进制自更新与无意义的 GitHub Releases 检查，并加固全量版本恢复（保护 >16 MiB 大文件、`.gitignore` 与依赖目录）及同轮多次模型重试的流式撤回。

#### English

- Merges upstream `v0.9.0` updates:
  - Adds Lore Entity Lens across the Writing editor and Game stage prose for non-destructive entity highlights, hover/click preview cards, optional keyword-alias matching, and quick-creating Lore from selected text.
  - Adds a streaming inline AI prose edit popover across Writing, Lore, and Game.
  - Adds a unified Command Palette (`⌘K` / `Ctrl+K`) with fuzzy scoring and MRU ordering across Writing, Lore, Game, and global workbench actions.
  - Adds a side-by-side Writing Reference Pane for chapters, outlines, and Lore; adds chapter insertion, delete-with-auto-renumber, and manual renumbering (continuous or per-volume, with automatic backup), plus scoped TXT export by volume, chapter, or outline range.
  - Unifies version snapshots, per-turn Agent checkpoints, and document/diff comments under one store with per-turn and per-file undo (replacing the separate redo button); pending `v0.8.0` review comments are backed up and migrated automatically on open. Also tracks prompt cache-write token usage and hardens stream recovery.
  - Fixes native Gemini HTTP 400 errors on multi-turn tool-call replay, Native Goal messaging and context inspection, duplicate replay and stale `provider-continuation` reuse in Native Game across Anthropic/OpenAI Responses/Gemini (with automatic backup and migration for `v0.8.0` story journals), while preserving the fork's isolated-`HOME` 1x Antigravity CLI runtime and persisted MCP bridge bindings.
- Streamlines the repository to self-built multi-arch Docker images only: removes non-Docker platform packaging and the upstream release mirror workflow, disables host binary self-update polling inside containers, and hardens full-workspace version restore (preserving >16 MiB files, `.gitignore` paths, and dependency directories) alongside multi-retry stream retractions.

## [v0.8.0fix5] - 2026-11-29

### Brief / 简要说明

#### 中文

- 将 Antigravity CLI（`agy`）外部运行时从临时 `--agent` 自定义代理切换为隔离 `HOME` 下的默认代理，规避 `agy 1.5.17+` 对自定义代理的 4× 高倍率配额消耗，全面恢复 1× 标准费率。

#### English

- Switches the Antigravity CLI (`agy`) runtime from temporary `--agent` custom agents to the default agent inside an isolated `HOME`, eliminating the 4x custom-agent quota multiplier on `agy 1.5.17+` for standard 1x billing.

### Fixed / 修复

- 移除临时 `--agent` 生成与调用，改以每会话隔离 `HOME` 与 `<dir>/work/.git` 边界运行 `agy` 默认代理（`agentScript=false`）：完全屏蔽宿主机全局插件、规则、自定义 Agent、MCP、hooks 与父仓库规则，支持超 20 KB 指令按 UTF-8 边界自动拆分到 `AGENTS.md` 与 `rules/denova-part-*.md`、`mcp_config.json` 暴露 `denova` 工具、白名单导入惰性路由配置及无密钥环 Linux 容器 OAuth 凭据双向原子同步；旧 `--agent` 缓存会话在升级后自动无缝重建。
- Removes temporary `--agent` definitions and runs `agy` on the default agent (`agentScript=false`) inside a per-attempt isolated `HOME` with a `<dir>/work/.git` discovery boundary: blocks host global plugins, skills, rules, custom agents, MCP servers, hooks, and parent repository rules, chunks instructions across `AGENTS.md` and `rules/denova-part-*.md`, exposes scoped `denova` MCP tools via `mcp_config.json`, forwards only allowlisted inert routing settings, and syncs file-based OAuth credentials bidirectionally for headless Linux containers; legacy `--agent` cached sessions rebuild transparently.

## [v0.8.0fix4] - 2026-11-27

### Brief / 简要说明

#### 中文

- 修复 Antigravity CLI（`agy`）在同一会话后续轮次恢复时丢失 Denova MCP 工作区工具（报错 `unknown tool: "call_mcp_tool"`）的问题，并支持旧会话与端口冲突时自动从会话记录无缝重建。

#### English

- Fixes Antigravity CLI (`agy`) losing Denova MCP workspace tools (`unknown tool: "call_mcp_tool"`) on resumed conversation turns, with automatic canonical-history session rebuilds for legacy caches or occupied ports.

### Fixed / 修复

- 修复 Antigravity CLI 外部运行时在 `--conversation` 恢复已有会话时因重连首轮已关闭的随机本地端口而丢失全部 Denova MCP 工具的问题：按会话持久化重绑本地 MCP 桥接端点与令牌，并在旧版缓存缺失或端口占用时自动通过规范会话日志透明重建会话。
- Fixes Antigravity CLI external runtime losing all Denova MCP tools on `--conversation` resumption when reconnecting to the closed first-turn ephemeral port: persists and rebinds the session-scoped loopback MCP bridge endpoint and token across turns and restarts, and transparently rebuilds from canonical history when legacy metadata is missing or the port is occupied.

## [v0.8.0fix3] - 2026-11-27

### Brief / 简要说明

#### 中文

- 修复打开「资料库」时在 Chrome 中触发页面假死及 `STATUS_ACCESS_VIOLATION` 崩溃的布局循环问题。
- 修复前端长期使用下的多处内存持续增长隐患：移除根组件重复的聊天实例、为常驻 Agent 标签与写作会话加入 LRU 上限与缓存清理、防止隐藏列表/后台标签流式队列无限积压、修复终端 WebGL2 上下文泄漏与设置页隐藏态轮询，并限制实时 SSE 帧合并大小。

#### English

- Fixes the Lore Library layout storm that caused page freezes and Chrome `STATUS_ACCESS_VIOLATION` crashes when opening the library.
- Fixes frontend memory growth across long sessions by removing the duplicate root chat hook, capping idle keep-alive agent tabs/sessions with LRU cleanup, guarding hidden `Virtuoso` loops and background streaming queues, releasing terminal WebGL2 contexts properly, pausing idle update polling when Settings is hidden, and capping live coalesced SSE delta frames.

### Fixed / 修复

- 修复「资料库」页面在可见挂载时因 `AdaptiveResizablePanes` 布局循环、`LoreIndexSortableCard` 重复重绑引用以及 `content-visibility: auto` 组合触发的渲染进程假死与 Chrome `STATUS_ACCESS_VIOLATION` 崩溃。
- Fixes Lore Library renderer freezes and Chrome `STATUS_ACCESS_VIOLATION` crashes caused by `AdaptiveResizablePanes` layout loops, unstable `LoreIndexSortableCard` refs, and `content-visibility: auto` ResizeObserver feedback.
- 修复前端内存与渲染性能问题：移除 `App.tsx` 重复挂载的 `useAgentChat`、限制常驻空闲 Agent 标签和写作会话并释放已关闭/淘汰会话状态、阻止隐藏聊天列表循环更新、为后台标签页流式批处理增加定时兜底与 `O(N)` 增量合并、显式释放终端 WebGL2 上下文、暂停隐藏设置页的空闲更新轮询，并限制实时 SSE 合并帧大小。
- Resolves frontend memory leaks and long-session bloat: removes the duplicate root `useAgentChat`, caps idle keep-alive agent tabs/sessions and prunes evicted/closed conversation state, guards hidden `Virtuoso` re-renders, adds background-tab streaming flush fallback and `O(N)` delta coalescing, explicitly releases terminal WebGL2 contexts, pauses idle Settings update polling when hidden, and caps live coalesced SSE delta frames.

## [v0.8.0fix2] - 2026-11-27

### Brief / 简要说明

#### 中文

- 容器镜像新增外部 Agent CLI（Antigravity CLI、Claude Code、Codex）按需安装/更新、统一网页 OAuth 登录/退出、已安装 CLI 定时自动更新与非特权容器沙箱适配，并新增内置终端 `agy` 预设。
- 全面加固 Agent 运行时恢复、工作区与版本恢复、聊天流滚动定位与并发安全，修复 Linux 下超长可移植文件名原子写触发 `file name too long` 的问题。
- 本 fork 工作流与文档收敛为纯 Linux / Docker 多架构（`linux/amd64`、`linux/arm64`）镜像发布模式。

#### English

- Adds on-demand managed installation and updates, unified web OAuth sign-in/sign-out, optional background auto-updates for installed CLIs, and unprivileged container sandbox adaptation for Antigravity CLI (`agy`), Claude Code (`claude`), and Codex (`codex`), plus an `agy` terminal command preset.
- Hardens agent runtime recovery, workspace storage and version restore, chat streaming scroll stability, and caps atomic replacement temp filenames within Linux's 255-byte `NAME_MAX`.
- Focuses fork CI and release workflows strictly on Linux and multi-arch Docker (`linux/amd64`, `linux/arm64`) publishing to GHCR.

### Added / 新增

- Docker 镜像默认开启非特权容器沙箱适配（`DENOVA_CONTAINER_SANDBOX=1`）与持久化托管 CLI 目录（`/data/.local/bin`），可在 **设置 → Agents → 运行时** 中按需校验安装/更新 Antigravity CLI、Claude Code 与 Codex，并通过统一网页 OAuth 登录与退出（凭据持久保存在 `/data` 下）。
- Enables unprivileged container sandbox adaptation (`DENOVA_CONTAINER_SANDBOX=1`) and managed CLI persistence (`/data/.local/bin`) in Docker images, letting users install/update verified Antigravity CLI, Claude Code, and Codex binaries on demand and sign in/out via unified web OAuth from **Settings → Agents → Runtime** with credentials persisted under `/data`.
- 新增已安装托管 CLI 的 24 小时后台自动更新开关（**设置 → 更新**），并在内置终端命令预设中新增 `agy`（Antigravity CLI）。
- Adds a 24-hour background auto-update toggle for already-installed managed CLIs (**Settings → Updates**) and an `agy` (Antigravity CLI) preset in built-in terminal commands.

### Fixed / 修复

- 修复原子文件替换在 Linux 下对接近 240 字节的 UTF-8 可移植文件名附加临时后缀后超过 255 字节上限的问题。
- Caps atomic file replacement temporary filename prefixes so maximum-length 240-byte UTF-8 portable filenames do not exceed Linux's 255-byte `NAME_MAX`.
- 加固 Agent 运行时恢复与协议流、工作区文件与版本恢复、扩展重装边界，以及聊天流式输出与上拉加载时的滚动定位稳定性。
- Hardens agent runtime recovery and protocol streams, workspace storage and version restore, extension reinstall boundaries, and chat streaming/prepend scroll stability.

### Changed / 变更

- 本 fork 的 CI 与发布工作流收敛为纯 Linux / Docker 多架构镜像流程，仅向 GHCR 发布 `linux/amd64` 与 `linux/arm64` 镜像，不再构建桌面端或创建 GitHub Releases。
- Streamlines fork CI and release workflows to Linux-only checks and multi-arch (`linux/amd64`, `linux/arm64`) GHCR Docker image publishing without desktop builds or GitHub Releases.

## [v0.8.0fix1] - 2026-11-25

### Brief / 简要说明

#### 中文

- 加固仅限宿主机执行的平台管理接口校验，防止通过反向代理转发头或 DNS Rebinding 绕过本机限制。
- 修复本 fork 一键安装脚本下载地址、思考过程展开偏好冲突、扩展与资源包宿主版本校验及更新说明对 `fixN` 补丁版本和 fork 发布页链接的支持，以及 OpenAI Responses 流内未分类错误未触发重试的问题。

#### English

- Hardens host-only platform management endpoint checks against reverse-proxy forwarded host headers and DNS rebinding.
- Fixes fork `install.sh` release downloads, duplicate thinking-expansion preferences, `fixN` hotfix version support in extension and resource-pack host checks alongside update notes (plus fork fallback links), and retries for unclassified OpenAI Responses in-stream errors.

### Security / 安全

- 加固仅限宿主机执行的平台管理接口校验，完整检查请求来源与 `Host` / `X-Forwarded-Host` 请求头，防止通过反向代理转发或 DNS Rebinding 绕过本机限制。
- Hardens host-only platform management endpoints by enforcing full local-request checks across client addresses and `Host` / `X-Forwarded-Host` headers, preventing bypasses via reverse proxies or DNS rebinding.

### Fixed / 修复

- 本 fork 的 `scripts/install.sh` 默认从 `brsbsc/denova` 下载并校验安装包，同时支持通过 `DENOVA_REPOSITORY` 覆盖目标仓库。
- Points this fork's `scripts/install.sh` installer to `brsbsc/denova` by default while supporting explicit repository overrides via `DENOVA_REPOSITORY`.
- 将思考过程自动展开收口到 `agent_trace_display` 偏好中，保留旧版 `auto_expand_thinking` 配置的向后兼容，并在会话流重连期间保留用户手动展开状态。
- Consolidates thinking auto-expansion into `agent_trace_display` while keeping legacy `auto_expand_thinking` fallback compatibility, and preserves manual expansion across live stream reattach.
- 扩展与资源包的最低宿主版本校验及更新说明现可正确支持 `fixN` 补丁版本，且更新说明加载失败时的兜底发布页链接指向本 fork 仓库。
- Extension and resource-pack host version checks alongside upgrade notes now properly support `fixN` hotfix versions, and fallback release links on update-note load failure point to this fork's repository.
- 修复 OpenAI Responses 协议流内返回未分类错误时未触发流内重试的问题，同时继续对不可重试错误立即停止。
- Retries unclassified errors returned inside OpenAI Responses streams while continuing to stop immediately on permanent errors.

## [v0.8.0] - 2026-11-22

### Brief / 简要说明

#### 中文

- 同步上游 v0.7.0–v0.8.0：新增 Grok Build 与 Antigravity CLI 运行时、Codex/Claude 原生工具与提问、游戏叙事规则就地调优与 SillyTavern 预设导入、一至三层章节结构转换、本地图表统计、未发送草稿恢复与角色卡同名资料审阅。
- 同步 MyGo 桌面分发与更新范围说明；本 fork 保持使用统计默认关闭、不弹出首次提示，且发布/同步流程适配新版 `denova-webui-*` 包命名。

#### English

- Syncs upstream v0.7.0–v0.8.0: adds Grok Build and Antigravity CLI runtimes, native tools and questions for Codex/Claude Code, in-place Game narrative rule tuning and SillyTavern preset import, 1–3 level manuscript structures, local chart statistics, unsent draft recovery, and duplicate review when importing character cards.
- Brings in MyGo desktop distribution and multi-version update notes; this fork keeps usage statistics off by default with no first-run notice, and adapts release/mirror packaging to the new `denova-webui-*` archive naming.

### Added / 新增

- 写作、通用对话和游戏可按会话选择 Grok Build 或 Antigravity CLI，外部模型列表加载更快，Codex App Server 兼容性也有改善。
- Choose Grok Build or Antigravity CLI per conversation in Writing, General Chat, and Game, with faster cached external model lists and improved Codex App Server compatibility.
- Codex 与 Claude Code 可直接使用原生读取、检索和 Shell 工具，原生提问与工具结果接入会话记录；写作和通用对话可复用已配置的原生浏览器／MCP 能力，受管正文编辑和游戏提交保留原有审阅与事务边界。
- Codex and Claude Code can use native read, research, and Shell tools, with questions and tool results preserved in conversation history. Writing and General can reuse configured native browser/MCP integrations while managed edits and Game submissions retain product review and transaction boundaries.
- 聊天和游戏按会话或分支保存未发送的文字，刷新页面或切回后可以继续编辑。
- Unsent text in chat and Game is saved per conversation or branch so you can keep editing after reloading or switching back.
- 导入角色卡时，可以逐项确认保留或覆盖同名资料。
- When importing a character card, choose whether to keep or replace each Lore entry with the same name.
- 新增 MyGo 桌面分发，提供 macOS Apple Silicon DMG 与 Windows x64 EXE，复用 Web 的写作、游戏和数据目录，支持原生目录选择、后台任务和整包更新。
- Adds a MyGo desktop distribution for macOS Apple Silicon (DMG) and Windows x64 (EXE), sharing Web writing, Game and data folders, with native folder selection, background tasks and whole-application updates.
- 游戏控制台支持就地开关、编辑当前故事的叙事规则，可恢复预设或另存为共享风格。叙事风格目录兼容导入 SillyTavern 聊天补全预设：直接导入保留条目、顺序与默认启停，也可由 AI 整理；不执行宏或扩展脚本。
- The Game console can toggle and edit story-specific narrative rules, restore preset defaults, or save a reusable style. The narrative style directory imports SillyTavern Chat Completion presets with their text, order, and default activation states, or optional AI adaptation; macros and extension scripts are not executed.
- 新建和导入作品可选择一至三层章节结构，支持空卷、空章与分节编辑；已有作品可在书籍管理中预览转换，自动保存恢复版本，目录、Agent 阅读顺序与 TXT 导出保持一致。
- New and imported books support one to three manuscript levels, empty volumes and chapters, and section editing. Book Management previews conversions and saves recovery versions; navigation, Agent reading order and TXT exports share the hierarchy.
- 共通一级菜单新增「统计」，提供写作趋势、稿量分布、章节进度、游戏每日回合与故事线活动、模型调用与 Token 图表；稿量变化和模型用量从升级后开始记录，游戏活动从现存故事日志读取。可在常规设置中关闭本地统计，保留已有记录与创作内容。
- A shared Statistics destination adds writing trends, manuscript and chapter charts, daily Game turns and story activity, model calls, and token breakdowns. Manuscript changes and model usage are recorded after upgrading; Game activity comes from retained story journals. Local statistics can be disabled in General settings while keeping existing records and creative content.

### Changed / 变更

- 游戏预设可以只定义状态表模板，由 Agent 在开局选择模板并创建状态对象；主角可以使用任意适用的模板。
- Game presets can provide templates without initial state objects. The Agent chooses templates and creates those objects at the opening. The player character can use any applicable template.
- 软件更新展示当前版本到目标版本的变化，按版本阅读简要说明和详情；更新完成后保留本次升级范围，并提供完整历史入口。
- Software updates show changes from the current version to the target, with per-version summaries and details. Completed upgrades retain their comparison range and link to the full history.
- 上游使用统计迁移至 PostHog；本 fork 仍保持默认关闭、不弹出首次提示，可在「设置 → 常规」中按需开启。
- Upstream usage statistics migrated to PostHog; this fork keeps collection off by default with no first-run notice, opt-in under Settings → General.

### Fixed / 修复

- 修复游戏切换回合版本后重新生成时丢失早期状态和规划的问题，并改善外部引擎中断后的回合恢复。
- Game retains earlier state and plans when regenerating after switching turn versions, and interrupted turns recover more reliably with external engines.
- 改善 WebUI 自动更新的进程交接；局域网浏览时，需要在宿主机完成的管理操作会给出明确提示。
- Improves WebUI update process handoff and identifies host-only management actions when browsing over the LAN.
- 修复作品文件结构变化后目录与统计未刷新，以及重新连接会话后实时执行过程无法展开的问题。
- Fixes stale navigation and statistics after project file structure changes, and live execution details that could not expand after reattaching to a conversation.

## [v0.6.3] - 2026-10-22

### Brief / 简要说明

#### 中文

- 同步上游 v0.6.3 及之后的更新：新增可选决策模型、资料正文提及检索，以及内置网文创作与互动游戏创作 Skill。
- 修复首次打开旧会话长时间停在“恢复中”、原文修改后批注阻断发送，以及 Windows 文件定位误报失败的问题。

#### English

- Syncs upstream v0.6.3 and later: optional decision models, Lore text-mention search, and built-in novel-writing and interactive-game design Skills.
- Fixes older conversations hanging on "recovering" when first opened, comments blocking messages after source edits, and false failures when revealing files on Windows.

### Added / 新增

- 可选决策模型支持游戏舞台素材选择、资料库语义分类和自动化语义触发，不确定或服务不可用时由语言模型兜底。
- Optional decision models handle Game stage media, Lore semantic classification, and automation semantic triggers, with language-model fallback for uncertain results or service failures.
- 资料详情新增「作品提及」：查找作品文件与指定故事分支的正文提及，定位文件或只读查看历史回合。
- Lore details now find text mentions in project files and a selected story branch, with file navigation and read-only historical narrative.
- 内置网文创作 Skill，支持构思、大纲、人物与规则设计、章节场景、长篇续航和改稿诊断。
- A built-in novel-writing Skill supports premises, outlines, characters and rules, scenes, long-form continuity, and revision.
- 内置互动游戏创作 Skill，支持游戏构思与核心循环、世界与角色资料库、状态系统、规则判定、游戏规划、开局回合和跑团诊断；Skills 库新增「游戏」分类。
- A built-in interactive-game design Skill covers game premises and loops, world and character Lore, state systems, rules and checks, planning, openings and turns, and play diagnostics; the Skills library adds a Game category.

### Fixed / 修复

- 修复编辑原文后批注阻断消息发送的问题；保留原文引用，并让 Agent 结合当前内容处理。
- Fixed document comments blocking messages after source edits; original quotes remain available for the Agent to reconcile with current content.
- 修复 Windows 文件定位已成功打开资源管理器却误报失败的问题。
- Fixed false failure reports after successfully revealing files in Windows Explorer.
- 升级后首次打开旧会话不再长时间停在“正在从持久化状态恢复”：恢复检查只读取该会话自己的子任务，不再加载项目里所有会话记录（会话记录很大时原先要几十秒到数分钟）。
- Opening an older conversation for the first time after an upgrade no longer hangs on "recovering from persisted state": the recovery check reads only that conversation's own delegated tasks instead of loading every conversation journal in the project, which took tens of seconds to minutes with large journals.

## [v0.6.2] - 2026-10-20

### Brief / 简要说明

#### 中文

- 同步上游 v0.6.0–v0.6.2：新增 DeepSeek、Perplexity、Tavily 搜索服务，游戏场景环境音，会话正文搜索与导出，以及后台自动更新。
- 非 Docker 运行的默认端口改为 7789/7788；Docker 镜像仍使用 8080。使用统计默认关闭。

#### English

- Syncs upstream v0.6.0–v0.6.2: DeepSeek, Perplexity and Tavily search, Game scene ambience, conversation body search and export, and background updates.
- Default ports for non-Docker runs change to 7789/7788; the Docker image still uses 8080. Usage statistics are off by default.

### Added / 新增

- 搜索支持 DeepSeek、Perplexity 和 Tavily，可在服务列表中管理密钥、选择默认服务并测试搜索；网页读取保持原有流程。
- Search supports DeepSeek, Perplexity, and Tavily with saved service credentials, a selectable default, and search testing; page reading keeps its existing flow.

- 游戏舞台支持选择资料库音频作为循环环境音，随回合与分支保存；新故事记住开局偏好与主角。
- Game stages can loop Lore audio as scene ambience saved with turns and branches; new stories remember opening preferences and protagonists.

- 写作与通用对话支持会话正文搜索、Markdown 导出和 `/snapshot` 工作区版本命令。
- Writing and General conversations add conversation body search, Markdown export and the `/snapshot` workspace version command.

- 语言模型连接与模型配置可单独停用；更新支持后台检查、可选自动下载，并在活动任务结束后重启。
- Model connections and profiles can be disabled individually. Updates gain background checks, optional automatic downloads and restart after active tasks.

- 新增不包含创作内容的使用统计（上游功能，数据发送到上游的 Umami Cloud 统计）。本 fork 默认关闭、不弹出首次提示，可在「设置 → 常规」中开启。
- Adds usage statistics without creative content (an upstream feature that reports to upstream's Umami Cloud). This fork keeps it off by default with no first-run notice; turn it on in Settings → General.

### Changed / 变更

- 非 Docker 运行的默认端口改为后端 7789、前端 7788；配置文件或环境变量指定的端口不受影响，Docker 镜像仍固定使用 8080。从 v0.5.1fixN 自动更新时首次启动沿用 8080，保证旧页面能重连。
- Default ports for non-Docker runs change to 7789 (backend) and 7788 (frontend). Ports set in configuration or environment variables are unaffected, and the Docker image still uses 8080. The first launch after an automatic update from v0.5.1fixN keeps 8080 so the old page can reconnect.

- 改善启动、页面切换、编辑器恢复、大资料库、版本比较、自动化目录和长会话历史的加载性能。
- Improves startup, navigation, editor restoration, large Lore libraries, version comparisons, Automation catalogs and long-session history.

### Fixed / 修复

- 修复游戏回合补齐状态与选项时丢失已接受正文上下文的问题，并保持正常续轮与冷恢复的消息顺序。
- Fixed lost accepted narrative context while completing Game turn state and choices, preserving message order during continuation and cold recovery.

- 修复已发送图片预览消失、流式正文截断或回退、思考重复，以及 Safari 输入框删除失效的问题。
- Fixes disappearing sent-image previews, truncated or regressing streamed text, duplicated reasoning and broken deletion in the Safari composer.

- 修复包含用户数据目录的代码项目添加失败，以及 Windows 环境找不到 `cmd` 时无法自动打开浏览器的问题。
- Fixes failed registration of code projects containing a user data directory, and browser opening on Windows when `cmd` is unavailable through the environment.

### Security / 安全

- 更新构建工具链与运行依赖，修复网络请求、文件访问和内容渲染相关的已知安全问题。
- Updates the build toolchain and runtime dependencies to fix known security issues in network requests, file access and content rendering.

## [v0.5.1fix18] - 2026-10-12

### Brief / 简要说明

#### 中文

- 同步上游更新：语言模型连接新增 Gemini 原生协议，插件可添加绑定 Project 的创作页面与宿主 Agent。
- 修复打开对话时消息列表先显示空白、向上滚动被拉回底部的问题，并缩短 Agent 恢复时的等待。

#### English

- Sync with upstream: language model connections add the native Gemini protocol, and plugins can add Project-bound creation pages with a host Agent.
- Fix the message list showing blank on opening a conversation and pulling a scroll-up back to the bottom, and shorten Agent recovery delays.

### Added / 新增

- 语言模型连接新增 Gemini 原生协议，支持工具调用、图片输入与会话恢复。
- Language model connections add the native Gemini protocol with tool calls, image inputs and session recovery.

- 插件可添加绑定当前 Project 的一级创作页面与宿主 Agent，支持 Project 作品目录、图像编辑、选区及多图参考；独立资源索引中的漫画示例复用 Agent、工具与 Skill，支持统一参考的整话生成、进度、中断续作和批量采用，作品保存于 comic/ 并保留图片历史。
- Plugins can add Project-bound creation pages with a host Agent, Project content directories, image edits, regions and multiple references. The comic example in the separate resource index uses the existing Agent, tools and a Skill for episode generation with shared references, progress, continuation and bulk adoption, saving artwork under comic/ with image history.

### Fixed / 修复

- 减少 Agent 恢复时重复扫描历史子任务、写作、通用会话、游戏分支及 Native 子会话日志的等待；连接恢复支持自动退避重试和失败后的手动重试，保留已接受的运行。
- Reduced Agent recovery delays from repeated scans of historical subtasks, Writing/General conversations, Game branches, and Native child-session journals. Connection recovery now retries with backoff and offers a manual retry while preserving accepted runs.

- 修复打开对话时消息列表在内容渲染完成前就显示出来的问题：列表会先出现一段空白，此时向上滚动会在内容就绪后被拉回底部。现在列表等最后一条消息渲染完成后再显示。
- Fix the message list being revealed before its content was rendered when a conversation opens: it showed a blank area first, and scrolling up at that moment was pulled back to the bottom once the content was ready. The list now stays hidden until its last message is rendered.

## [v0.5.1fix17] - 2026-10-11

### Brief / 简要说明

#### 中文

- 修复通过局域网 HTTP 地址访问时，写作 Agent 面板无法显示、提示「前端渲染异常」的问题。

#### English

- Fix the writing Agent panel failing to render with a "frontend render error" when Denova is opened through a plain-HTTP LAN address.

### Fixed / 修复

- 修复通过 `http://局域网地址` 访问时界面报 `crypto.randomUUID is not a function` 的问题：浏览器只在 HTTPS 或本机地址下提供该接口。v0.5.1fix16 的写作 Agent 面板因此无法显示，导出、资料索引、插件面板和游戏播放器也存在同样的隐患。
- Fix `crypto.randomUUID is not a function` when Denova is opened as `http://<LAN address>`: browsers provide that API only over HTTPS or on the local machine. It broke the writing Agent panel in v0.5.1fix16, and export, the Lore index, plugin panels and the game player had the same latent failure.

## [v0.5.1fix16] - 2026-10-11

### Brief / 简要说明

#### 中文

- 同步上游更新：市场与扩展合并为统一的资源中心，设置页改为分组导航，`/new` 取代 `/clear`。
- 修复长时间工具调用时浏览器内存持续增长，以及显示连接重连时的状态与报错问题。

#### English

- Sync with upstream: the Marketplace and Extensions merge into one resource center, Settings gains grouped navigation, and `/new` replaces `/clear`.
- Fix browser memory growing during long tool loops, and status and error reporting when the display connection reconnects.

### Added / 新增

- 资源发现、已安装扩展和导入来源合并为统一的资源中心；导入支持直接选择本机扩展目录。
- Resource discovery, installed extensions and import sources merge into one resource center. Imports can read a local extension directory directly.

- 设置新增「市场」一节，可将资源索引改为自定义的 HTTPS 地址；已安装的资源包不受影响。
- Settings adds a Market section to point the resource index at a custom HTTPS URL. Installed packages are unaffected.

- 游戏舞台新增行高调节；新建故事默认沿用本书上一个故事的叙事风格。
- The game stage adds a line-height control. New stories default to the narrative style of the book's last story.

### Changed / 变更

- 写作和通用对话用 `/new` 新建独立会话，替代 `/clear`；原会话的历史、目标和待办完整保留。
- Writing and General conversations use `/new` to start an independent session instead of `/clear`, preserving the original history, Goal and Todo.

- 设置页改为分组导航，切换分区时保留尚未保存的修改。
- Settings uses grouped navigation and keeps unsaved edits when switching sections.

### Fixed / 修复

- 修复 Agent 连续执行大量工具调用时，浏览器每收到一段新内容都复制已完成结果、内存持续增长的问题。
- Fix the browser copying completed results on every new chunk during long Agent tool loops, which made memory grow continuously.

- 修复显示连接重连时把进行中的任务显示为新提交，以及任务在连接建立前已结束时弹出错误的问题。
- Fix a reconnecting display connection showing a running task as newly submitted, and an error appearing when the task finished before the connection was established.

## [v0.5.1fix15] - 2026-10-11

### Brief / 简要说明

#### 中文

- 修复长会话在压缩上下文后，会话记录急剧膨胀并最终耗尽内存、导致 Denova 被系统终止的问题。

#### English

- Fix long conversations whose session record grew rapidly after context compaction until Denova ran out of memory and was terminated by the system.

### Fixed / 修复

- 修复会话压缩上下文后，Agent 每执行一步都把整段保留消息重复写入会话记录的问题：数小时的工具调用可让单个会话记录增长到数 GB，加载历史时占用同等规模的内存。现在记录不再重复保存消息，加载历史与恢复会话时逐条读取。已经膨胀的会话仍可打开，但体积不会缩小、加载较慢，建议新建会话继续。
- Fix the Agent rewriting the whole retained message window into the session record on every step once a conversation had been compacted: hours of tool calls could grow a single session record to several GB, and loading history used a comparable amount of memory. Records no longer repeat messages, and history loading and session recovery read one record at a time. Conversations that already grew remain readable but keep their size and load slowly; continue in a new conversation.

## [v0.5.1fix14] - 2026-10-09

### Brief / 简要说明

#### 中文

- 设置里的「默认语言模型」不再提供无效的「默认（尚未配置）」选项：没有可沿用的默认模型时，只能从已添加的模型中选择。

#### English

- The "Default language model" setting no longer offers a "Default (Not configured)" option that selects nothing: when there is no default model to fall back to, only the models you added can be chosen.

### Fixed / 修复

- 修复设置里的「默认语言模型」在没有可沿用的默认模型时仍显示「默认（尚未配置）」选项的问题：选中它等于没有默认模型。现在该选项只在确实存在可沿用的默认模型时出现，未选择时显示「尚未配置」。
- Fix the "Default language model" setting still showing a "Default (Not configured)" option when there is no default model to fall back to: choosing it left no default model. The option now appears only when such a default exists, and the field reads "Not configured" until a model is chosen.

## [v0.5.1fix13] - 2026-10-09

### Brief / 简要说明

#### 中文

- 修复长思考过程的显示越来越落后于模型的问题：模型早已输出完毕，界面仍在缓慢显示思考内容，后续工具调用也被推迟数分钟。
- 修复子 Agent 任务很快结束时结果可能送不到父 Agent、停止 Codex 对话时可能没有真正中断的问题。

#### English

- Fix the display of a long thinking process falling further and further behind the model: the interface kept slowly showing thinking long after the model had finished, delaying the following tool calls by minutes.
- Fix a quickly finished sub-agent task's result sometimes never reaching the parent Agent, and stopping a Codex conversation sometimes not interrupting Codex.

### Fixed / 修复

- 修复长思考过程（数万 token）的显示越来越落后于模型的问题：处理每一小段思考内容的开销随已输出长度增长，导致思考内容在模型输出完毕后仍需数分钟才显示完，其后的工具调用也随之推迟。
- Fix the display of a long thinking process (tens of thousands of tokens) falling further and further behind the model: handling each piece of thinking cost more as the block grew, so the thinking took minutes to finish appearing after the model was done, and the tool calls after it waited as well.

- 修复子 Agent 任务在很短时间内结束时，结果可能一直送不到父 Agent 的问题。
- Fix a sub-agent task's result sometimes never reaching the parent Agent when the task finished very quickly.

- 修复停止 Codex 对话时，若工具调用恰好同时结束，可能没有真正中断 Codex 的问题。
- Fix stopping a Codex conversation sometimes not interrupting Codex when a tool call ended at the same moment.

- 每轮对话不再重新启动一次 Shell 来查询版本，Windows 上每轮响应可快约 0.4 秒。
- Each turn no longer starts the shell again to ask its version, saving about 0.4 seconds per turn on Windows.

## [v0.5.1fix12] - 2026-10-09

### Brief / 简要说明

#### 中文

- 修复手动压缩某个 AgentChat 会话的上下文时，其他会话的发送、配置和恢复请求被阻塞的问题。

#### English

- Fix manual context compaction in one AgentChat conversation blocking message, configuration and recovery requests in other conversations.

### Fixed / 修复

- 修复手动压缩 AgentChat 上下文时阻塞其他会话发送、配置和恢复请求的问题，并避免应用关闭等待压缩模型响应。
- Fix manual AgentChat context compaction blocking message, configuration and recovery requests in other conversations and app shutdown waiting for the compaction provider.

## [v0.5.1fix11] - 2026-10-08

### Brief / 简要说明

#### 中文

- 修复远程访问登录可被绕过的问题，并为登录增加失败限速。
- 合并上游最新功能：资料库重做（文档式索引、分类、多图与音频素材）、市场与资源包、扩展与插件、游戏舞台背景与角色差分。
- 应用内更新改为从本 fork 的 Release 获取，并修复 `fixN` 版本的比较与手动上传。
- 修复保存 Agent 状态和会话记录时，磁盘写入失败未被发现的问题。

#### English

- Fix a remote access login bypass and slow repeated sign-in failures.
- Merge the latest upstream features: the reworked Lore library (document-style index, categories, multiple images and audio), the Marketplace and resource packages, extensions and plugins, and Game stage backgrounds and character sprites.
- In-app updates now come from this fork's releases, with `fixN` versions compared correctly and accepted by manual upload.
- Fix failed disk writes going unnoticed while saving Agent state and session records.

### Security / 安全

- 修复远程访问登录可被绕过的问题：经同机反向代理或隧道访问时，伪造的 `X-Forwarded-For` 不再被当作本机请求；免登录的本机访问现在还要求请求的 `Host` 是 `localhost` 或回环地址，阻止 DNS 重绑定。通过自定义主机名访问本机的用户需改用 `localhost`，或开启局域网访问后登录。
- Fix a remote access login bypass: a forged `X-Forwarded-For` sent through a same-host reverse proxy or tunnel is no longer treated as a local request, and password-free local access now also requires a `localhost` or loopback `Host`, which blocks DNS rebinding. Users who open the local instance through a custom host name must use `localhost` or enable LAN access and sign in.

- 远程访问登录增加失败限速：同一地址连续失败 5 次后，每次再尝试需等待 1 分钟；等待结束后正确密码仍可登录，其他设备不受影响。
- Remote access sign-in now slows repeated failures: after 5 failures in a row from one address, each further attempt waits 1 minute. The right password works again after the wait, and other devices are unaffected.

### Added / 新增

- 资料库新增文档式资料索引，支持自定义与自动分组、逐项双向关联和实时预览；按组直接向写作与游戏 Agent 注入名称、简介或全文，并可按组名或全文关键词查询。
- Lore adds a document-style index with custom and automatic groups, shared item associations and live previews. Groups directly inject names, briefs or full text into Writing and Game, with group queries and full-body keyword search.

- 资料正文支持通过 @ 搜索插入名称引用、点击查看资料与反向引用；缺失引用和改名影响有明确提示，写作与游戏共用。
- Lore bodies support @ search for name references, linked previews and backlinks, with missing-reference and rename notices shared across Writing and Game.

- 资料库默认分类统一为角色、地点、组织、物品和世界设定；支持作品内自定义分类、改名、排序和移入后删除。旧分类自动映射并先备份，正文、标签和素材关联保留。
- Lore defaults to Characters, Locations, Organizations, Items and Worldbuilding, with project-local custom categories, renaming, ordering and deletion after moving entries. Upgrades back up and map old categories while preserving content, tags and media associations.

- 资料库新增分类卡片总览，支持封面上传、生成与选择、批量补齐封面或追加图片，以及带版本恢复点的批量删除。
- Lore adds a categorized card overview with cover upload, generation and selection, batch cover completion or image creation, and batch deletion protected by a recovery version.

- 游戏舞台支持由 Agent 按回合选择资料库背景与角色差分，多角色并列显示，支持开局选择默认背景、独立控制动态背景与角色差分，并提供文字遮罩和隐藏文字按钮；演出随故事分支保存，素材错误不阻塞剧情。
- Game stages support per-turn Lore backgrounds and character sprites selected by the Agent, multiple characters, an opening default background, independent dynamic-background and sprite controls, a reading scrim and text hiding. Presentation follows story branches, and invalid materials never block the story.
- 资料项支持多图与音频素材、网络图片引用与按需保存到项目、独立说明、作品内复用和封面选择；生成图片追加保存，素材随资源包导入导出，版本恢复保留历史可能引用的媒体。旧版单图资料继续保留其属性与封面关系。
- Lore items support multiple images and audio, web image references with optional local copies, per-item descriptions, project-local reuse and explicit covers. Generated images are appended, resource packs include materials, and version restores retain historical media. Existing single-image Lore retains its attributes and cover associations.
- 新增市场与统一导入导出：从独立索引发现包含创作方案、Skills、资料、插件和游戏的资源包，预览并组合交付内容，统一管理来源、更新策略与备份恢复，保留各模块的编辑和使用入口。
- Added a Marketplace and shared import/export: discover packages with creative setups, Skills, Lore, plugins and games through an independent index, preview and bundle resources, and manage sources, update policies and backups while keeping editing in each module.
- 资源包可推荐背景与创作方案，用户可逐项采纳为书籍的新故事默认值；已有故事、全局偏好与用户自行调整保持独立，资源更新不会重新应用推荐。
- Packages can recommend backgrounds and creative setups for per-book new-story defaults, adopted field by field. Existing stories, global preferences and user choices remain independent; updates never reapply recommendations.
- 新增统一扩展管理与工作台开发流程：支持从 GitHub 或本地安装游戏和插件、按提交检查更新，以及启停、独有设置表单、模板创建、构建、独立预览与导出。
- Added unified extension management and workbench development: install games and plugins from GitHub or local files, check upstream updates, enable, configure through forms, create, build, preview and export.
- 游戏页支持在新建故事线时选择已安装游戏、设置默认游戏，并按故事线保存和恢复各自的进度；游戏可使用工具插件与私有 NPC。
- Games now supports installed game types and a default game during storyline creation, with separate persistent saves, shared tool plugins and private NPCs.
- 插件支持按场景供 Agent 使用的工具、无需模型的用户命令和独立面板，可组合资料库、文本与图像生成、项目内容保存及导入导出；项目可独立停用插件并配置模型，关闭与撤权按使用范围停止任务。
- Plugins support context-specific Agent tools, direct user commands and independent panels, combining Lore, text and image generation, and Project content persistence and transfer. Projects can disable plugins and bind models; closing or revoking access stops the owned work.

### Fixed / 修复

- 修复保存 Agent 状态文件或追加会话记录时，磁盘写入或定位失败未被发现、仍把不完整内容当作成功保存的问题；现在会报告错误并保留原有内容。
- Fix failed disk writes or seeks while saving Agent state files or appending session records going unnoticed and being treated as saved. The error is now reported and the previous content is kept.

- 应用内更新改为从构建所属仓库的 Release 获取，fork 构建不再被上游安装包替换；修复 `fixN` 版本号比较错误导致漏报更新，以及手动上传 `fixN` 安装包被判为无效的问题。此版本之前的 fork 构建仍指向上游，需手动升级一次。
- In-app updates now come from the releases of the repository that built the app, so a fork build is no longer replaced by an upstream package. Fix `fixN` versions being ordered incorrectly, which hid available updates, and `fixN` packages being rejected by manual upload. Fork builds older than this version still point upstream and need one manual upgrade.

- 修复 Gemini Agent 工具调用后的签名丢失问题，支持连续工具调用与暂停后恢复。
- Fix lost Gemini signatures after Agent tool calls, preserving successive calls and paused-task recovery.

- 修复 Native Agent 历史压缩后被严格聊天模板以 400 错误拒绝、无法继续执行的问题。
- Fix Native Agent continuation after history compaction being rejected with HTTP 400 by strict chat templates.

- 修复长篇游戏故事刷新时的历史加载变慢：先显示近期回合，上翻或跳转时自动补取历史，执行详情按需展开，完整故事与 Agent 上下文保持保留。
- Fixed slow history loading when refreshing long Game stories: show recent turns first, load earlier history on scroll or navigation, and fetch execution details on expansion while preserving the complete story and Agent context.

- 修复远程 ZIP 与 Skill 下载绕过代理的问题，资源下载统一遵循环境变量和系统代理设置。
- Fix remote ZIP and Skill downloads bypassing proxies; resource downloads consistently use environment and system proxy settings.

## [v0.5.1fix9] - 2026-10-08

### Brief / 简要说明

#### 中文

- 修复输入框上方排队指令的按钮无法点击的问题；旧任务遗留的排队指令可在空闲或新任务运行时删除，写作指令可退回编辑。
- 修复任务中断后恢复冲突导致 Agent 界面持续卡在重连状态的问题。

#### English

- Fix the queued instruction buttons above the composer not responding to clicks; instructions left by an earlier task can be deleted while idle or during a new task, and returned to the writing editor.
- Fix recovery conflicts leaving the Agent interface stuck reconnecting after a task is interrupted.

### Fixed / 修复

- 修复任务中断后恢复冲突导致 Agent 界面持续卡在重连状态的问题。
- Fix recovery conflicts leaving the Agent interface stuck reconnecting after a task is interrupted.
- 旧任务遗留的排队指令可在空闲或新任务运行时删除，写作指令可退回编辑，不影响新任务。
- Allow queued instructions from earlier tasks to be deleted while idle or running a new task, and returned to the writing editor without affecting the new task.

## [v0.5.1fix8] - 2026-10-07

### Brief / 简要说明

#### 中文

- 模型服务在流式输出中途报告临时错误时自动重试，不再直接中断任务。
- 修复删除项目唯一会话被拒绝后仍清除 Goal 和 Agent 恢复状态的问题。

#### English

- Retry automatically when the model provider reports a transient error partway through a stream instead of ending the run.
- Fix rejected deletion of a project's only conversation clearing its Goal and Agent recovery state.

### Fixed / 修复

- 修复删除项目唯一会话被拒绝后，Goal 和 Agent 恢复状态仍被清除的问题。
- Fix rejected deletion of a project's only conversation clearing its Goal and Agent recovery state.
- 修复模型服务在流式输出中途报告临时错误时，任务直接失败而不自动重试的问题。
- Fix runs failing instead of retrying when the model provider reports a transient error partway through a stream.

## [v0.5.1fix7] - 2026-10-06

### Brief / 简要说明

#### 中文

- 修复单轮运行很长时对话页面越来越卡直至无法操作的问题。

#### English

- Fix conversation pages slowing down until unusable during a very long single run.

### Fixed / 修复

- 修复单轮运行很长（大量思考与工具调用）时，写作与工作台对话页面越来越卡直至无法操作的问题；刷新页面也不再回到卡顿状态。
- Fix the Writing and workbench conversation pages slowing down until unusable during a very long single run with heavy reasoning and many tool calls; reloading the page no longer returns to the stalled state.

## [v0.5.1fix6] - 2026-10-05

### Brief / 简要说明

#### 中文

- 修复 DeepSeek 等思考计入输出上限的模型上，自动压缩上下文与 Goal 评估反复失败的问题。

#### English

- Fix automatic context compaction and Goal evaluation repeatedly failing on models whose reasoning counts toward the output cap, such as DeepSeek.

### Fixed / 修复

- 修复思考计入输出上限的模型（如 DeepSeek）在自动压缩上下文时只产生思考、没有摘要正文，导致压缩反复失败、长会话最终超出上下文上限的问题。
- Fix automatic context compaction repeatedly failing on models whose reasoning counts toward the output cap (such as DeepSeek), which returned reasoning without a summary and let long sessions exceed the context limit.
- 修复思考计入输出上限的模型（如 DeepSeek）在 Goal 回合结束评估时只产生思考、没有评估结论，导致 Goal 评估失败、自动续跑中断的问题。
- Fix Goal evaluation failing and autonomous continuation stopping on models whose reasoning counts toward the output cap (such as DeepSeek), which returned reasoning without a verdict.

## [v0.5.1fix5] - 2026-10-05

### Brief / 简要说明

#### 中文

- 修复长时间流式思考时浏览器内存持续增长、页面因内存不足崩溃的问题。

#### English

- Fix browser memory growing during long reasoning streams until the page crashed with Out of Memory.

### Fixed / 修复

- 修复写作与对话 Agent 长时间流式思考时，每次刷新的消息快照都被保留、浏览器内存持续增长直至页面因内存不足崩溃的问题。
- Fix writing and chat Agent streams retaining every refreshed message snapshot during long reasoning, which grew browser memory until the page crashed with Out of Memory.

## [v0.5.1fix4] - 2026-10-05

### Brief / 简要说明

#### 中文

- 降低长时间流式正文与思考的渲染内存开销；思考默认收起，并提供自动展开设置。

#### English

- Reduce rendering memory during long text and reasoning streams; keep thinking collapsed by default and add an automatic expansion preference.

### Changed / 调整

- 思考内容默认收起，可在外观设置中开启自动展开；手动展开和收起仍可使用。
- Keep thinking content collapsed by default and allow automatic expansion in appearance settings, while preserving manual controls.

### Fixed / 修复

- 长文本停用逐词动画，收起思考时立即卸载正文并限制摘要长度，降低长时间流式生成的浏览器渲染内存开销。
- Disable word animations for long text and unmount collapsed thinking content immediately with bounded previews to reduce browser rendering memory during long streams.

## [v0.5.1fix3] - 2026-10-04

### Brief / 简要说明

#### 中文

- 手动压缩立即显示执行状态，失败时显示具体原因并恢复重试，防止重复提交和压缩期间误切换会话。

#### English

- Show manual compaction progress immediately, expose failures and restore retries, and prevent overlapping submissions or session switches during compaction.

### Fixed / 修复

- 修复 `/compact` 请求等待期间没有反馈、失败被静默处理的问题；错误在会话内显示，不遮挡窄屏发送按钮。
- Fix missing feedback while `/compact` is pending and silently handled failures; show errors in the conversation without obscuring the send button on narrow screens.

## [v0.5.1fix2] - 2026-10-04

### Brief / 简要说明

#### 中文

- 修复长会话超限后自动与手动压缩仍被拒绝的问题，恢复原会话的压缩与继续执行。

#### English

- Fix automatic and manual compaction being rejected after long conversations exceed context limits, restoring compaction and continuation in the same session.

### Fixed / 修复

- 压缩请求的预算估算、超限校验和实际发送使用一致的工具定义，避免分批压缩时被额外工具定义再次挤出上下文窗口。
- Use the same tool schemas for compaction capacity estimates, input validation, and provider calls, preventing extra schemas from overflowing bounded summary batches.

## [v0.5.1fix] - 2026-10-04

### Brief / 简要说明

#### 中文

- 修复长时间流式输出中重复拆分正文与思考段，导致浏览器消息状态膨胀、内容显示不完整的问题。
- 减少长会话读取与外部运行时控制开销，并修复子 Agent 命令重试和外部运行时流兼容问题。
- 本 fork 从已验证源码构建安装包和 Docker 双架构镜像，镜像版本为 `v0.5.1fix`。

#### English

- Fix repeated text and reasoning segments during long streams that inflate browser message state and leave displayed content incomplete.
- Reduce long-session loading and external runtime control overhead, and fix child Agent retries and external stream compatibility.
- This fork builds verified source packages and dual-architecture Docker images tagged `v0.5.1fix`.

### Fixed / 修复

- 修复长时间流式输出中，事件缺口通知反复拆分同一正文或思考段，导致浏览器消息状态膨胀、内容显示不完整的问题。
- Fix event gap notifications repeatedly splitting the same text or reasoning segment during long streams, inflating browser message state and leaving displayed content incomplete.
- 修复子 Agent 刚启动时，相同命令重试可能被误判为输入冲突的问题。
- Fix identical command retries being rejected as input conflicts while a child Agent is starting.
- 修复外部运行时压缩上下文期间，状态查询可能连带阻塞其他会话控制操作的问题。
- Fix status queries during external runtime context compaction blocking controls in other conversations.
- 外部运行时逐条保存控制回执，避免长会话在追加指令、暂停和结束任务时反复保存全部历史回执；升级时备份并转换已有记录，保留未完成任务和命令重试结果。
- External runtimes persist control receipts incrementally instead of rewriting all historical receipts when accepting guidance, pausing, or finishing tasks. Existing records are backed up and converted while preserving unfinished tasks and command retry results.
- 修复打开或切换到包含大量整章写入的长会话时，页面长时间占满 CPU、无法操作的问题。
- Fix the page pinning the CPU and becoming unresponsive when opening or switching to a long session with many whole-chapter writes.
- 修复打开包含大量整章写入的长会话时，后端长时间占满 CPU、页面无法打开的问题。
- Fix the backend pinning the CPU for minutes, leaving the page unable to load, when opening a long session with many whole-chapter writes.
- 修复 Claude Code 2.1.286 及以上版本输出界面刷新事件时，Claude 运行时任务以 `decode Claude stream` 错误中断的问题。
- Fix Claude runtime tasks failing with `decode Claude stream` when Claude Code 2.1.286 or later reports UI refresh events.

- 自动更新固定发布包校验，支持断点续传、安装中断恢复和启动确认；失败保留诊断与程序备份，刷新页面后仍可继续已准备的更新。
- Automatic updates pin package checksums, resume downloads, recover interrupted installation and verify startup. Failures retain diagnostics and program backups; staged updates survive page reloads.

- 修复大型项目移除时长时间无响应的问题，减少版本状态查询的文件读取，并避免将源码 Git 仓库误当作创作版本历史。
- Fix long stalls when removing large projects, reduce file reads for version status, and keep source Git repositories separate from creative version history.

### Changed / 变更

- 书籍素材按封面、资料库、写作、游戏分类，游戏素材按故事线分目录，文件名与业务身份解耦；属性与关联继续由资料记录和会话持有，仅无日志的生成保存额外来源信息。升级时先备份再迁移旧路径；恢复书籍历史版本时保留后来生成的媒体，并转换其中的旧路径。
- Book assets are grouped by Covers, Lore, Writing and Game, with Game files scoped to each Story and filenames independent of business identity. Product records and journals retain attributes and references; only generation without a journal needs extra provenance. Upgrades back up and migrate old paths. Restoring book history retains newer media and converts restored legacy paths.

- 旧 Skill 来源和自动更新选择迁入统一安装记录，正文不变，旧来源文件在移除前保留事务备份；降级 v0.5.0 需恢复这些文件才能继续使用原来源和自动更新信息。
- Skill sources and existing update preferences move into shared installation records without changing content. Old source files are backed up before removal; downgrading to v0.5.0 requires restoring them to recover source and automatic-update information.

## [v0.5.1] - 2026-09-28

### Brief / 简要说明

#### 中文

- 减少长会话在历史压缩、恢复和复用外部运行时会话时的开销。
- 修复 Native Agent 工具审批与暂停恢复，以及外部运行时取消排队写入后无法继续会话的问题。
- Skills 支持中文等多语言名称。

#### English

- Reduce long-conversation overhead during compaction, recovery, and external runtime session reuse.
- Fix Native Agent tool approvals and paused-task recovery, and unblock external runtime conversations after cancelling queued writes.
- Support multilingual Skill names, including Chinese.

### Added / 新增

- Skills 支持中文等多语言名称，可通过名称显式调用。
- Skills support multilingual names, including Chinese, with explicit invocation by name.

### Fixed / 修复

- Native Agent 在写作、通用对话与游戏中压缩历史后，只保留活动上下文，并在版本一致时直接恢复，减少长会话的历史读取与检查点开销；已有会话和旧检查点仍可读取、恢复。
- After compaction, Native Agent keeps an active context window for Writing, General, and Game and reuses aligned checkpoints, reducing long-session history reads and checkpoint work. Existing conversations and older checkpoints remain readable and recoverable.

- 修复 Native Agent 在本轮引用文件或项目指令修改后，工具审批失败或暂停任务无法继续的问题。新任务恢复时保留本轮已接受的上下文，下一轮读取最新内容。
- Fix Native Agent tool approvals and paused-task continuation after referenced files or project instructions change. New tasks retain accepted context on resume and read current content on the next turn.

- 写作与通用对话复用外部运行时会话时，跳过不必要的完整历史加载，减少长会话的准备开销。
- Skip unnecessary full-history loading when Writing and General conversations reuse an external runtime session, reducing preparation overhead for long conversations.

- 修复写作与通用对话使用外部运行时时，取消排队中的写入后无法继续会话或切换运行时的问题。
- Fix external-runtime Writing and General conversations remaining blocked after cancelling a queued write, preventing continuation or runtime switching.

## [v0.5.0] - 2026-09-22

### Brief / 简要说明

#### 中文

- 写作、通用对话与游戏支持 Native、Codex 和 Claude Code，可使用本机登录或兼容的 API 模型，并在回合间切换。
- 支持任务暂停与重启后恢复、读取本地图片，改善长任务与多图会话的压缩和断流重试。
- 新增游戏语音朗读、可搜索和更新的 Skills 技能库，以及安装包上传更新。
- 升级会自动备份受影响的会话记录；v0.4.5 无法直接读取新版记录，降级需恢复升级前备份并另行保留新增内容。

#### English

- Writing, General chat, and Game support Native, Codex, and Claude Code, with local sign-in or compatible API models and runtime switching between turns.
- Pause tasks and resume after restart, inspect local images, and use more reliable compaction and stream retries for long tasks and image-rich conversations.
- Added Game read-aloud, a searchable Skills library with updates, and updates from uploaded release archives.
- Affected conversation journals are backed up before upgrading. v0.4.5 cannot read the new records; downgrading requires restoring pre-upgrade backups and separately preserving newer content.

### Added / 新增

- 写作、通用对话、游戏及对应自定义 Agent 可在回合间切换 Native、Codex 和 Claude Code，使用本机登录或 Denova 中兼容的 API 模型。外部引擎保留持续会话和自身压缩；写作与通用对话支持 Goal，游戏不支持 Goal。
- Writing, General chat, Game, and their custom Agents can switch between Native, Codex, and Claude Code between turns using local sign-in or compatible API models in Denova. External engines retain their sessions and native compaction; Goals are supported in Writing and General chat, but not Game.

- 写作与游戏支持暂停整个 Agent 任务并在重启后继续，保留已接收输入、子任务和游戏已接纳草稿；可核实结果不明的中断操作或取消任务。
- Pause an entire Writing or Game Agent task and continue after restart, preserving accepted input, child tasks, and accepted Game drafts; verify uncertain interrupted operations or cancel the task.

- 游戏支持 OpenAI 兼容的语音朗读，可配置声线、自动朗读、引号与动作过滤，并控制暂停、语速和音量。
- Game supports OpenAI-compatible read-aloud with voice selection, automatic reading, quoted-text and action filters, pause, playback speed, and volume controls.

- Skills 新增可搜索的卡片式技能库和启用开关，可使用 `~/.agents/skills` 通用技能；远程安装支持默认关闭的每日自动更新，并保护本地修改、保留备份。
- Skills has a searchable card library with availability controls, optional shared Skills from `~/.agents/skills`, and opt-in daily updates for remote installs with local-edit protection and backups.

- Agent 可通过 `read` 查看本地图片与生成图；写作和游戏保留读取时的图片副本，重启后仍可分析。
- Agents can inspect local and generated images with `read`; Writing and Game retain captured image copies for analysis after restart.

- 支持在设置中上传 GitHub Release 安装包，离线校验后重启安装。
- Upload a GitHub Release archive in Settings, validate it offline, and restart to install.

### Fixed / 修复

- 改善写作与游戏的长任务、多图会话及重复压缩，避免误报容量不足和摘要来源不匹配；保留当前要求、近期工具结果与图片输入，超大工具输出可回读完整文件，重启后摘要仍可用。
- Improve compaction for long tasks, image-rich conversations, and repeated Game summaries, avoiding false capacity errors and source mismatches. Preserve current instructions, recent tool results, and image inputs; oversized tool output remains readable from files, and checkpoints survive restart.

- 修复生成中途断流无法重试的问题，重试等待可取消，且不会执行未接纳响应中的工具。
- Retry interrupted model streams with cancellable backoff and prevent tool execution from unaccepted responses.

- 修复设置部分保存失败后状态不同步、重试仍提交已撤回草稿的问题；保留未保存修改并展示逐文件结果。
- Fix stale settings state and retries submitting withdrawn drafts after partial saves; preserve unsaved edits and show per-file outcomes.

### Changed / 变更

- v0.4.5 无法读取新版任务恢复、压缩、外部运行时记录及 Agent Profile 配置。首次升级写入前为对应 journal 保留 `.pre-resilience-v1.bak`、`.pre-incremental-compaction-v2.bak` 或 `.pre-external-runtime-v1.bak`；旧游戏摘要会从原始历史重建。切回 Native 不会降级格式，降级需退出应用、恢复最早的升级前备份，并另行保留后续内容及配置。
- v0.4.5 cannot read the new task recovery, compaction, external runtime records, or Agent Profile settings. Before the first upgraded write, affected journals receive `.pre-resilience-v1.bak`, `.pre-incremental-compaction-v2.bak`, or `.pre-external-runtime-v1.bak`; old Game checkpoints are rebuilt from original history. Switching back to Native does not downgrade the format. To downgrade, stop the app, restore the earliest pre-upgrade backup, and separately preserve newer content and settings.

## [v0.4.5] - 2026-09-09

### Brief / 简要说明

#### 中文

- 修复写作与游戏的手动压缩和长故事反复压缩，摘要在继续回合与重启后保持有效。
- 修复版本对比显示旧快照中的运行时文件，以及 Windows 开发环境的请求连接延迟。
- 更新默认创作指令与内置叙事风格，迁移前备份旧默认内容，保留用户自定义内容。

#### English

- Fixed manual compaction in Writing and Game and repeated compaction in long stories; summaries remain valid across subsequent turns and restarts.
- Fixed version comparisons exposing runtime files from older snapshots and request connection delays in Windows development.
- Updated default creative instructions and built-in narrative styles, backing up retired defaults and preserving user customizations.

### Changed / 调整

- 清理默认创作指令中的破限提示，移除“直白情色”内置叙事风格；升级时备份并清理未修改的旧默认内容，保留用户自定义内容。
- Remove unrestricted-content instructions from the default creator template and retire the Direct Erotica preset; back up unchanged released defaults during migration and preserve user customizations.

### Fixed / 修复

- 修复写作和游戏在查看上下文分析或重启后无法手动压缩的问题，以及游戏继续回合后摘要失效、长故事反复压缩的问题。
- Fix manual context compaction after context analysis or restart in writing and games, and preserve game checkpoints across subsequent turns to prevent repeated compaction in long stories.

- 版本对比沿用当前文件排除规则，不再显示旧快照中的会话锁等运行时文件；改善 Windows 开发环境的 API 连接复用与本机双栈连接。
- Apply current file exclusions to historical version comparisons so runtime files such as session locks stay hidden; improve API connection reuse and local dual-stack connections in Windows development.

## [v0.4.4] - 2026-09-08

### Brief / 简要说明

#### 中文

- 首次开启局域网访问时自动生成随机用户名和密码，支持查看、复制与重新生成密码。
- 修复局域网地址误用代理虚拟网卡、开发环境端口不正确的问题。
- 修复长写作会话无法继续、子 Agent 结果读取失败，以及 Windows 版本管理报错。
- 修复同一轮对话中后续工具审批失败或卡片消失的问题，可连续审批并继续执行。
- 更新编辑器和 HTML 清理依赖，修复已知安全问题。

#### English

- Automatically generate a random username and password when enabling LAN access for the first time, with password viewing, copying, and regeneration.
- Fixed LAN links selecting proxy tunnel addresses or the wrong port in development.
- Fixed long writing conversations failing to continue, completed SubAgent result reads, and version management errors on Windows.
- Fixed subsequent tool approvals failing or disappearing within a run, allowing consecutive approvals and continued execution.
- Updated editor and HTML sanitization dependencies to address known security issues.

### Changed / 调整

- 首次开启局域网访问时自动补齐缺失的用户名和密码并一并保存，已有凭据继续保留；新密码可在当前设置页面查看、复制或重新生成。
- Enabling LAN access now generates and saves missing credentials together while preserving existing credentials; newly entered or generated passwords can be viewed, copied, or regenerated in the current settings page.

### Fixed / 修复

- 局域网链接优先使用有效的内网地址，跳过代理使用的测试网段，并在本机开发代理下沿用实际网页端口；地址提示与配对二维码保持一致。
- LAN links now prefer valid private network addresses, exclude proxy benchmarking networks, and preserve the actual web port behind a local development proxy; displayed addresses and pairing codes stay consistent.

- 修复 Windows 上活动会话的锁文件导致版本状态读取及快照创建失败的问题。
- Fixed active session lock files blocking version status and snapshot creation on Windows.

- 修复长写作会话因上下文索引错位而无法继续的问题，已有会话可在重新加载后正常续写。
- Fixed context index mismatches blocking long writing conversations; existing sessions can continue after reloading.

- 修复同一轮对话后续工具审批提交失败，以及待审批卡片被历史刷新覆盖的问题。
- Fixed subsequent tool approvals failing within a run and history refreshes hiding pending approval cards.

- 修复多个观察者同时读取子 Agent 完成结果时，会话句柄关闭导致的偶发失败。
- Fixed intermittent completed SubAgent result reads failing when another observer closes the shared session handle.

### Security / 安全

- 更新 Tiptap 与 DOMPurify，修复编辑器属性处理及 HTML 清理中的已知安全问题。
- Updated Tiptap and DOMPurify to fix known security issues in editor attribute handling and HTML sanitization.

## [v0.4.3] - 2026-09-07

### Brief / 简要说明

#### 中文

- 改善手机网页与 PWA 的写作、游戏、导航和输入体验。
- 修复局域网登录与刷新后的认证，支持一次性二维码登录。
- 修复 Agent 设置保存覆盖无关配置，并将异常对话历史的影响限制在对应会话内。

#### English

- Improved writing, gameplay, navigation, and input on mobile web and PWA.
- Fixed LAN sign-in and authentication after refresh, with one-use QR sign-in.
- Prevented Agent settings saves from overwriting unrelated profiles and isolated invalid conversation history to the affected session.


### Changed / 调整

- 优化手机网页与 PWA 的导航、写作和游戏交互：全屏工作面板、独立正文与 Agent 视图、剧情历史与分支列表，以及适应软键盘的输入布局；保留桌面布局。
- Improved mobile web and PWA navigation, writing, and gameplay with full-screen panels, separate editor and Agent views, readable story history and branches, and keyboard-aware input while preserving desktop layouts.

### Fixed / 修复

- 异常对话历史仅阻止对应会话或故事加载，避免影响其他会话和工作台使用。
- Invalid conversation history now blocks only the affected session or story, keeping other conversations and the workbench usable.

- 修复切换模型或保存 Agent 设置时覆盖无关配置文件的问题；按文件检查冲突并保留可恢复的变更记录。
- Fixed model selection and Agent settings saves overwriting unrelated profiles; each changed file now checks for conflicts and retains recoverable history.

- 修复局域网登录页面无法显示及刷新后反复认证的问题；浏览器可保持登录 30 天，并支持本机生成短时一次性登录二维码和链接。
- Fixed LAN sign-in pages failing to load and repeated authentication after refresh; browsers stay signed in for 30 days and can connect through short-lived, one-use QR codes and links created on the host.

## [v0.4.2] - 2026-09-06

### Brief / 简要说明

#### 中文

- 改善本地推理服务的内置工具调用兼容性，保留完整参数说明和执行校验。
- 记住手动选择的模型与思考强度，供后续同类对话和新故事使用。

#### English

- Improved built-in tool compatibility with local inference services while retaining full parameter guidance and execution validation.
- Remembered manually selected models and thinking levels for subsequent conversations of the same kind and new stories.

### Changed / 调整

- 手动调整模型或思考强度后，后续同类对话和新故事会沿用该选择，减少重复配置。
- Subsequent conversations of the same kind and new stories reuse manually selected models and thinking levels, reducing repeated setup.

### Fixed / 修复

- 简化内置工具的参数 Schema，改善本地推理服务的工具调用兼容性，同时保留参数校验和状态提交约束。
- Simplified built-in tool parameter schemas for local inference compatibility while preserving argument validation and state submission guarantees.

## [v0.4.1] - 2026-09-06

### Brief / 简要说明

#### 中文

- 修复工作台变更审阅页面崩溃、刷新后仍反复报错的问题。
- 明确 Agent 资料库写入规则：按人物、地点等独立实体或主题分条维护，更新时保留已有有效设定。

#### English

- Fixed workbench change-review crashes that could recur after refreshing.
- Clarified Agent lore-writing guidance to maintain separate entities or topics and preserve valid existing canon during updates.

### Fixed / 修复

- 修复正式构建中打开或恢复工作台变更审阅标签时出现 React 渲染异常、刷新后仍无法恢复的问题。
- Fixed a React rendering crash when opening or restoring workbench change-review tabs in production builds, including crashes that persisted after refreshing.

## [v0.4.0] - 2026-09-05

### Brief / 简要说明

#### 中文

v0.4.0 的核心是重建创作工作台与 Agent 执行底座：围绕 Project 统一创作资源，让持续对话、任务执行与恢复使用一致的会话机制。

- **统一 Project 工作台**：新增通用 Agent，书籍与本地目录都可作为项目；写作、游戏与共通工具采用并列导航，共享文件、资料库、终端和版本历史，支持多会话并行。
- **重建 Agent 运行与恢复**：统一保存对话、工具结果与任务状态，支持运行中追加指令、中断后继续及刷新或重启后恢复；新增自定义主 Agent、Goal 和脚本编排，统一管理 Skills、协作与权限。
- **重组游戏创作流程**：从组合预设改为故事自身配置，规划模板独立复用；单页完成开局，在故事控制台调整规划、事件与状态，并可从任意已保存回复创建分支。
- **统一模型接入**：语言与图像模型采用可复用的“连接 + 模型”配置，扩展 Responses、Anthropic、Gemini Image、Seedream 与 ComfyUI 等接入。
- **项目数据可整体迁移**：受管项目使用稳定身份和相对路径，退出应用后可将完整 `.denova` 目录跨 Windows、WSL、Linux 与 macOS 搬迁，保留会话、版本和附件。

**升级注意**：v0.3.3 数据按支持范围保留或先备份再迁移；旧全局 Automation 须在项目内重新创建，旧 Config Manager 历史不再展示，部分模型与上下文选项需重新设置。旧游戏预设中的自定义规划 Markdown 保留在备份中，不自动转换。

#### English

v0.4.0 rebuilds the creation workbench and Agent runtime around Projects, giving ongoing conversations, task execution, and recovery a consistent session model.

- **Unified Project workbench**: General Agents, Books, and local directories share project tools and parallel conversations; Writing, Game, and shared tools use peer navigation.
- **Rebuilt Agent runtime**: Conversations, tool results, and task state persist together, with follow-ups, resumable interruptions, restart recovery, custom main Agents, Goals, and scripting.
- **Restructured Game creation**: Stories own their settings; reusable Planning Templates, single-page setup, the Story Console, and branching from any saved reply reshape the workflow.
- **Unified model setup**: Reusable connections and model profiles expand language and image-provider support.
- **Portable project data**: Managed Projects retain history, versions, and attachments when moving the complete `.denova` directory across supported systems after shutdown.

**Upgrade note**: Supported v0.3.3 data is retained or migrated after backup. Recreate global Automations within Projects; old Config Manager history is no longer displayed, and some model/context options need reselection. Custom planning Markdown from old Game Presets remains in backups and is not converted automatically.

### Major changes / 重大变更

#### 中文

- **以 Project 统一创作工作台与资源。** 从写作、游戏模式切换改为并列一级导航；新增通用 Agent，书籍和任意本地目录可运行多个通用或写作会话。Files、资料库、阅读器、终端与版本历史在工作台内共享，配置对话与 Automation 也归入 Project 会话。双栏布局可持久保存，文件按类型使用文档、源码或图片视图，并共享自动保存、冲突保护与版本恢复。
- **以持久会话重建 Agent 执行。** 写作、通用对话、图像、自动化与游戏复用统一运行机制；每个逻辑会话以一份日志保存对话、工具结果、Goal、待办和上下文压缩等恢复状态，减少刷新、重连和重启后的丢失或重复。运行中可追加 Follow Up，中断后可继续；会话独立保存模型与权限。新增自定义主 Agent、Goal、JavaScript `script` 编排和 Project `AGENTS.md`，既有 Skills 与 SubAgent 协作纳入统一配置和执行机制，支持 Ask、Write、Full access 权限模式。主 Agent 默认自行处理任务，仅在用户或 Skill 明确要求时委派。Agent 配置本身也作为受管 Project 管理，可通过会话、Files 与版本历史维护。
- **将游戏规划与故事配置分开。** v0.3.3 由组合预设提供的叙事、事件、检定、状态与图像选择，现在直接保存在故事上；规划独立为五种内置方式及可自定义的规划模板。创建故事采用单页开局，故事控制台集中管理规划、事件与状态，并支持从任意已保存 AI 回复创建和管理分支。创作者可以分别调整故事的运行配置与后续剧情规划。
- **将模型服务连接与模型选项分开。** 同一连接可复用到多个模型，支持语言模型发现、批量添加和连接测试；协议覆盖 OpenAI Chat Completions、Responses、Anthropic Messages 及自定义兼容端点。图像接入扩展为 OpenAI Images、xAI/Grok、火山方舟 Seedream、Google Gemini Image 与 ComfyUI Workflow，多图任务保留部分成功结果。思考强度与单模型输出上限统一配置，改善长会话、工具调用和不同服务商之间的兼容性。
- **让项目数据脱离本机绝对路径。** 受管 Project 使用稳定 Project ID，数据目录内引用改为规范相对路径；退出 Denova 后，完整 `.denova` 目录可跨 Windows、WSL、Linux 与 macOS 移动或复制，会话、游戏、版本、附件、工具产物和自动化随项目保留。v0.3.3 数据按支持范围先备份再迁移；外部 Project 的内容不包含在数据目录内，不承诺随目录跨系统迁移。

#### English

- **One Project workbench for creation and resources.** Peer top-level navigation replaces Writing/Game mode switching. General Agents are added, and Books or arbitrary local directories can run multiple General or Writing conversations. Files, Lore, Reader, terminals, and version history share the workbench; configuration conversations and Automations also belong to Project sessions. Persistent split layouts and file-appropriate document, source, or image views share autosave, conflict protection, and version restoration.
- **An Agent runtime built around durable sessions.** Writing, General chat, Image, Automation, and Game share execution mechanisms. Each logical session keeps conversations, tool results, Goals, todos, and context-compaction state in one journal, reducing loss or duplication after refresh, reconnect, or restart. Runs accept follow-ups and support resumable interruptions; sessions retain their own model and permissions. Custom main Agents, Goals, JavaScript scripting, and Project instructions extend the existing Skills and SubAgent capabilities under shared configuration and execution, with Ask, Write, and Full access modes. Delegation remains opt-in through user or Skill instructions. Agent configuration is itself managed as a Project with conversations, Files, and version history.
- **Game planning separated from story settings.** Narrative, event, check, state, and image selections previously supplied by composition presets now belong directly to each story. Planning becomes independently reusable through five built-in approaches and custom Planning Templates. Single-page setup, a consolidated Story Console, and branching from any saved AI reply let creators adjust story settings and future plot plans separately.
- **Model connections separated from model options.** Multiple models reuse one connection, with language-model discovery, batch addition, and connection tests. Protocols include OpenAI Chat Completions, Responses, Anthropic Messages, and custom-compatible endpoints. Image support covers OpenAI Images, xAI/Grok, Volcengine Ark Seedream, Google Gemini Image, and ComfyUI Workflow, preserving partial success in multi-image jobs. Unified thinking settings and per-model output caps improve long-session, tool-call, and provider compatibility.
- **Project data independent of host paths.** Managed Projects use stable IDs and normalized relative references. After Denova exits, the complete `.denova` directory can move or be copied across Windows, WSL, Linux, and macOS with sessions, Game state, versions, attachments, tool artifacts, and Automations intact. Supported v0.3.3 data migrates after backup. External Project contents are outside the data directory and are not covered by this cross-system portability guarantee.

### Incompatible data changes / 用户数据不兼容变更

- v0.3.3 的游戏预设不再作为运行时组合配置。故事首次打开时会先备份原故事日志和引用的旧预设，再保留当时实际生效的叙事、事件、检定、状态、图像及规则展示配置，并切换到默认规划模板；旧预设中的自定义规划 Markdown 不自动转换，原内容保留在迁移备份中。
- v0.3.3 Game Presets no longer act as runtime composition settings. When a story is first opened, Denova backs up its journal and referenced legacy preset, preserves the effective narrative, event, check, state, image, and rule-visibility selections on the story, and selects the default Planning Template. Custom planning Markdown is not converted automatically and remains available in the migration backup.
- v0.3.3 的独立 Config Manager 会话、专属设置和用户级全局 Automation 任务文件会保留，但不再展示、触发或参与运行；后续配置对话使用对应 Project 的统一会话列表，需要继续使用的 Automation 须在对应 Project 下重新创建。
- Standalone v0.3.3 Config Manager sessions, dedicated settings, and user-level global Automation files are retained but no longer displayed, triggered, or used at runtime. Future configuration conversations use the Project's shared conversation list, and Automations that remain needed must be recreated in that Project.
- v0.3.3 的旧思考、输出上限、工具结果保留、低层 Cleanup 与 `labs.continual_learning` 设置不再生效；升级后需重新选择当前选项。有效用户级 Agent 设置会在备份后迁入 `.denova/agents` Profile，Project 覆盖继续保留。
- Legacy v0.3.3 thinking, output-limit, tool-result retention, low-level Cleanup, and `labs.continual_learning` settings no longer take effect and must be reselected where applicable. Active user-level Agent settings are backed up before migration into `.denova/agents` Profiles, while Project overrides remain intact.

### Major fixes / 重要修复

- 修复 Agent 流式输出和子 Agent 写作时界面明显卡顿的问题。
- Fixed severe UI stalls during Agent streaming and delegated writing.
- 修复子 Agent 成功写入文件后被错误标记为失败、导致主 Agent 重复写入的问题。
- Fixed delegated Agents reporting failure after successful file writes, which could cause the parent Agent to repeat the writes.

- Agent 首轮上下文现在直接包含当前可用的 Skill 目录，按名称加载只需一次工具调用；显式 `/<skill-name>` 仍会直接预载，减少等待和无效上下文消耗。
- The first Agent context now includes the available Skill catalog, so loading by name takes one tool call; explicit `/<skill-name>` invocations remain preloaded, reducing latency and unnecessary context usage.

- 修复首次切换 v0.3.3 书籍时工作区路径与 Project ID 短暂不同步而报错的问题；切换现在会一次发布完整 Project 身份，无需刷新恢复。
- Fixed first-switch errors for v0.3.3 Books caused by the workspace path and Project ID updating separately; switches now publish one complete Project identity without requiring a refresh.
- 修复数据目录绝对路径参与 Project 与会话身份，以及部分 v0.3.3 游戏故事含旧上下文事件的问题；搬迁或升级后不再出现历史消失、重复 Project 或故事无法打开，迁移会先备份原始数据再原子更新。
- Fixed absolute data-directory paths participating in Project and session identity, along with obsolete context events in some v0.3.3 Game stories. Relocation or upgrade no longer causes missing history, duplicate Projects, or stories that fail to open, and migrations back up source data before atomic updates.
- 修复跨轮、工具调用、刷新、重连、中断、继续或重启后推理上下文、消息、工具结果和已提交内容丢失或重复的问题；主动中断现在进入可恢复暂停，Token 校准不会再下调保守上下文估算。
- Fixed reasoning context, messages, tool results, or committed content being lost or duplicated across turns, tool calls, refresh, reconnect, interruption, continuation, or restart. User interruption now creates a resumable pause, and token calibration no longer lowers conservative context estimates.
- 修复写作与资料编辑中的自动保存、外部修改合并、评论消费和版本恢复问题，避免草稿被覆盖或已提交反馈重复出现。
- Fixed autosave, external-edit merging, comment consumption, and version restoration in Writing and Lore, preventing draft overwrites and submitted feedback from reappearing.
- 修复游戏检定重复应用故事修正、重生成重试丢失原回合、生成中调校丢弃正文，以及空回合崩溃、历史跳转和刷新后重复回放等问题；规则模板修正由后端解析，大成功与大失败仅由自然 20/1 触发。
- Fixed Game checks applying story tuning twice, regeneration retries losing their target, tuning during generation discarding prose, empty-turn crashes, incorrect history navigation, and settled content replaying after refresh. Rule-template modifiers are resolved by the backend, and critical success or failure requires a natural 20 or 1.
- 修复内置终端退出、重连、主题和 PTY 生命周期问题，交互式 CLI 退出后可可靠返回原工作目录的 Shell。
- Fixed embedded-terminal exit, reconnect, theme, and PTY lifecycle issues so interactive tools reliably return to the shell in the original working directory.
- 修复 DeepSeek、MiniMax、Claude 等模型及游戏回合输出上限过低，以及 DeepSeek 思考模式在工具结果投影或启动 SubAgent 后未回传 `reasoning_content` 而失败的问题。
- Fixed incorrectly low output limits for DeepSeek, MiniMax, Claude, and Game turns, plus DeepSeek thinking-mode failures when `reasoning_content` was not replayed after tool-result projection or SubAgent startup.
- 模型回复达到输出或上下文限制、被内容过滤或被服务商标记未完成时，会保留已生成内容、按真实原因提示并阻止执行可能残缺的工具参数；模型最大输出 Token 现在同时参与上下文预算，压缩摘要使用独立的有界输出。
- Model responses that reach output or context limits, are content-filtered, or are marked incomplete now retain generated content, report the actual reason, and block potentially partial tool arguments. Model output caps now also participate in context budgeting, while checkpoint summaries use their own bounded output.
- 应用内更新在 Release 缺少 `checksums.txt` 时会拒绝安装，不再跳过完整性校验。
- In-app updates now refuse releases without `checksums.txt` instead of skipping integrity verification.
- 升级 Go、`go-git` 与 `x/image` 安全基线，修复标准库、Git 路径/符号链接和 WebP 解码相关漏洞。
- Upgraded Go, `go-git`, and `x/image` security baselines to address standard-library, Git path/symlink, and WebP decoding vulnerabilities.

## [v0.3.3] - 2026-07-25

- 修复写作编辑器与对话框切换时输入法被重置的问题。
- Fixed IME resets when switching between the Writing editor and chat.
- 每个 Markdown 文件使用独立撤销历史，跨标签页撤销不再串改内容。
- Each Markdown file now has an isolated undo history, preventing cross-tab edits during undo.

## [v0.3.2] - 2026-07-23

- Agent 对话按 Run 聚合为可折叠的执行过程；工作台支持跨 Project、多会话真正并行运行。
- Agent conversations are grouped into collapsible run histories, while Workspace supports true concurrent conversations across Projects.
- Skills 新增分类与能力声明，工具参数支持安全规范化，网页搜索支持可替换 Provider 与抓取回退。
- Skills gained categories and capability declarations, tool arguments gained safe normalization, and web access gained replaceable search providers and fetch fallbacks.
- 编辑器自动保存和 Git 自动版本改为修改后延迟执行，并用 revision/CAS 与三方合并保护并发编辑。
- Editor autosave and Git versions now run after edit idle periods, with revision/CAS checks and three-way merging for concurrent changes.
- 游戏历史、模型上下文和 UI 展示拆分为独立投影，并强化最新回合编辑、重生成与恢复的一致性。
- Game history, model context, and UI rendering now use separate projections with safer latest-turn editing, regeneration, and recovery.

## [v0.3.1] - 2026-07-23

- Agent Trace 支持复制 Run ID 和导出完整 JSONL；前端独立启动可显式指定后端端口。
- Agent Trace can copy Run IDs and export complete JSONL traces; standalone frontend startup can target an explicit backend port.
- 修复端口冲突、Windows 设置自动保存和游戏正文候选重复等关键问题。
- Fixed important port-conflict, Windows settings-autosave, and duplicate Game narrative issues.

## [v0.3.0] - 2026-07-22

- 写作模式新增持久化 Change Review、正文评论、跨重启 Undo/Redo、正则替换和带备份的全局替换。
- Writing added durable Change Review, document comments, restart-safe undo/redo, regex replacement, and backed-up workspace-wide replacement.
- 游戏模式新增导演运行策略、故事级状态结构、Actor 归档/恢复、状态布局、回复修正和全屏导演台。
- Game added Director policies, story-scoped state schemas, Actor archive/restore, state layouts, response correction, and a full-screen Director Desk.
- 自动保存、三方合并、工作区变更账本、崩溃恢复与活动任务重连统一为更可靠的数据保护链路。
- Unified autosave, three-way merging, workspace change journals, crash recovery, and active-task reconnection into a safer data pipeline.
- 新增上下文检查、完整 Trace、更平滑的流式展示和 Unicode 规范化安全升级。
- Added context inspection, complete traces, smoother streaming, and a Unicode normalization security update.

## [v0.2.0] - 2026-07-15

- 写作工作台与 AI 互动叙事统一到长期创作架构，明确 Story Director、Actor State、事件、TRPG、资料与历史边界。
- Unified the Writing workbench and interactive narrative around clear Story Director, Actor State, event, TRPG, Lore, and history boundaries.
- Agent/Subagent 新增可配置 Skills、上下文压缩、工具结果策略、运行计划、自动化和本地 Trace。
- Agent and Subagent workflows gained configurable Skills, context compaction, tool-result policies, plans, automation, and local traces.
- 游戏当前状态改为摘要优先的自适应布局，并支持安全恢复无效的旧预设覆盖。
- Game Current State moved to an adaptive summary-first layout with safe recovery for invalid legacy preset overrides.
- 资料库新增按需加载、批量读取、revision 保护和 Tavern 角色卡/世界书导入。
- Lore gained on-demand loading, batch reads, revision protection, and Tavern character-card/world-book imports.

## [v0.1.18] - 2026-07-01

- 完成 Denova 品牌与分发命名切换，Release 包只提供 `denova` / `denova.exe`。
- Completed the Denova branding and distribution rename; release packages now use only `denova` / `denova.exe`.
- 新增新用户引导、消息中心、PWA/移动端主屏和前端内嵌自托管能力。
- Added onboarding, a message center, PWA/mobile home-screen support, and embedded-web self-hosting.
- 完善移动端写作与游戏的输入、弹窗、文件操作、故事记忆与分支导航。
- Expanded mobile Writing and Game input, dialogs, file actions, story memory, and branch navigation.
- 改进书籍封面、互动图像、Plan Mode 和资源保存冲突保护。
- Improved book covers, interactive images, Plan Mode, and resource-save conflict protection.

## [v0.1.17] - 2026-06-27

- 新增章节插图与互动图像生成工作流，并完善模型设置和故事开局交互。
- Added chapter-illustration and interactive-image workflows, with improved model settings and story-opening controls.

## [v0.1.16] - 2026-06-27

- 新增图像生成配置和默认模型别名支持。
- Added image-generation settings and default model aliases.

## [v0.1.15] - 2026-06-27

- 完善 Writing Agent 配置、运行控制和应用内更新体验。
- Improved Writing Agent configuration, run controls, and in-app updates.

## [v0.1.14] - 2026-06-26

- 新增写作 Skill 预设、配置工具和 Subagent 会话详情，并强化 Agent 启动与更新稳定性。
- Added Writing Skill presets, configuration tools, and Subagent session details, while improving Agent startup and updater reliability.

## [v0.1.13] - 2026-06-24

- 改进 Agent 上下文缓存、配置资源管理和移动端适配，并隔离配置管理会话。
- Improved Agent context caching, configuration resources, mobile layouts, and Config Manager session isolation.

## [v0.1.12] - 2026-06-20

- 重构互动故事记忆与状态 Schema，并补充上下文控制和失败重试。
- Reworked interactive-story memory and state schemas with stronger context controls and retry behavior.

## [v0.1.11] - 2026-06-18

- 新增故事开局、资料启用状态、Tavern 卡导入与记忆召回。
- Added story openings, Lore enablement, Tavern-card import, and memory recall.
- 新增自动化触发、消息收件箱、GitHub Release 更新器和深浅主题。
- Added automation triggers, an inbox, a GitHub Release updater, and light/dark themes.

## [v0.1.10] - 2026-06-12

- 改进工作区删除与恢复安全性。
- Improved workspace deletion and recovery safety.

## [v0.1.9] - 2026-06-12

- 修复空工作区启动、Skills 与互动叙事回归，完成核心架构稳定性清理。
- Fixed empty-workspace startup, Skills, and interactive-story regressions, with core architecture stabilization.

## [v0.1.8] - 2026-06-11

- 新增网页搜索和自定义 Skills。
- Added web search and custom Skills.

## [v0.1.7] - 2026-06-10

- 新增现有小说导入、自动化、工作区版本历史、中英文本地化和全局字号设置。
- Added existing-novel import, automation, workspace version history, Chinese/English localization, and global font sizing.

## [v0.1.6] - 2026-06-05

- 新增角色状态跟踪，增强资料管理，并将版本能力收敛为本地快照。
- Added character-state tracking, improved Lore management, and consolidated versioning around local snapshots.

## [v0.1.5] - 2026-06-02

- 资料库迁移为结构化数据并支持渐进加载与批量操作；资料、导演和写作工作区升级为完整 IDE 页面。
- Migrated Lore to structured storage with progressive loading and batch operations, and promoted Lore, Director, and Writing surfaces to full IDE pages.
- 互动故事新增回合版本切换、行动候选和按 Agent 配置的模型 Profile。
- Interactive stories gained turn versioning, action choices, and per-Agent model Profiles.

## [v0.1.4] - 2026-05-29

- 建立可玩的互动故事工作台，支持流式回合、状态、分支路线、行动候选和可中断生成。
- Introduced the playable interactive-story workbench with streaming turns, state, branch routes, action choices, and interruptible generation.
- 资料库升级为结构化 Lore Item，并新增资料 Agent、导演配置和 Tavern v2 角色卡导入。
- Upgraded Lore to structured items and added a Lore Agent, Director configuration, and Tavern v2 character-card import.
- 写作工作台新增作品统计，并统一写作与游戏的紧凑导航、字体和布局设置。
- Added manuscript statistics and unified compact navigation, typography, and layout controls across Writing and Game.

## [v0.1.3] - 2026-05-24

- 工作区新增多 Tab、分层设置、无工作区引导和 `brainstorm.md` 创作流程。
- Added multi-tab workspaces, layered settings, empty-workspace onboarding, and the `brainstorm.md` creation flow.
- Agent 新增异常中断恢复、上下文边界和场景化风格规则。
- Added Agent interruption recovery, context boundaries, and scene-specific style rules.

## [v0.1.2] - 2026-05-18

- 新增多会话管理、`/clear` 上下文分界、可调工作区布局和章节版本 Diff/回滚界面。
- Added multi-session management, `/clear` context boundaries, resizable workspace layouts, and chapter version diff/rollback views.

## [v0.1.1] - 2026-05-17

- 发布基于 React、TipTap 与 Go/Hertz 的首个 Web 小说 IDE，包含文件树、Markdown 编辑、自动保存和三栏工作区。
- Released the first web novel IDE based on React, TipTap, and Go/Hertz, with a file tree, Markdown editing, autosave, and a three-pane workspace.
- 创作 Agent 支持 SSE 流式输出、思考与工具时间线、中断、风格引用和 `CREATOR.md` 指令。
- The Writing Agent supports SSE streaming, reasoning/tool timelines, interruption, style references, and `CREATOR.md` instructions.
- 新增本地版本管理、书籍切换和基础会话持久化，并移除旧 TUI。
- Added local version management, book switching, and basic session persistence, and removed the former TUI.
