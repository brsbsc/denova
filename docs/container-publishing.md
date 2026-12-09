# 容器镜像构建与 GHCR 发布

本仓库仅从自身源码构建并发布多架构 Docker 镜像（`linux/amd64`、`linux/arm64`）到 `ghcr.io/brsbsc/denova`，不构建 Windows / macOS 安装包或桌面端，也不创建 GitHub Releases。

## 发布工作流

仓库提供两条基于 `ubuntu-latest` 的 Docker 发布工作流，均使用内置 `GITHUB_TOKEN`（仅需 `packages: write`，无需额外 PAT）：

1. **`Release`（`.github/workflows/release.yml`）**：推送 `v*` 标签（如 `v0.9.0`、`v0.9.0fix1`）或手动触发（`workflow_dispatch`）时运行。
   - 先核验该提交已通过完整 Linux CI（`Full CI`）并取得对应的前端构建产物；未运行过完整 CI 时自动派发并等待完成。
   - 使用 `scripts/build-github-release.sh` 仅为 `linux-x64` 与 `linux-arm64` 编译内嵌前端的 `denova` 二进制并打包 Skills、内置 ripgrep 与许可证（不打包 `denova-updater`）。
   - 解压到 `dist/docker/{amd64,arm64}` 后，分别构建并对 `linux/amd64` 与 `linux/arm64` 执行完整容器冒烟测试（`docker/smoke-test.sh`）：核对版本号、HTTP 页面、未登录拦截、登录与设置读取、外部 Agent 运行时托管与网页 OAuth 能力、`/data/.local/bin` 权限、无 `denova-updater` 残留、非 root 运行（UID `10001`）以及重启后的配置与会话持久化。
   - 双架构冒烟测试全部通过后，推送多架构镜像 `ghcr.io/brsbsc/denova:<tag>`，默认同步更新 `ghcr.io/brsbsc/denova:latest`（手动触发时可取消勾选 `latest`），并写入 `org.opencontainers.image.revision` 标签记录源码提交。
2. **`Publish Docker image`（`.github/workflows/docker-image.yml`）**：仅支持手动触发（`workflow_dispatch`），用于在已验证过的历史 Git 标签上直接重新编译 Linux 双架构包、执行双架构冒烟测试并推送 GHCR 镜像，跳过完整 CI 门禁。

## 首次启用权限检查

1. 在仓库 **Actions** 页面确认工作流已启用，并允许 `GITHUB_TOKEN` 具备 `packages: write` 权限；若同名 GHCR 包已存在，需在该包的 **Actions access** 中授权本仓库。
2. 首次发布后，在 **Packages → denova → Package settings** 检查可见性；如需匿名拉取，将包设为 Public（公开源码仓库不代表包默认公开）。
3. 发布 job 限制在 `brsbsc/denova` 仓库执行；迁移到其他 fork 时需修改工作流中的仓库条件与镜像地址。

## 运行容器

在仓库根目录创建 `docker/.env` 设置首次登录账号（此文件已被 Git 忽略）：

```dotenv
DENOVA_USERNAME=admin
DENOVA_PASSWORD=replace-with-your-own-password
DENOVA_IMAGE_TAG=latest
```

密码需为 1–72 个 UTF-8 字节。在仓库根目录执行（PowerShell 与 Bash 命令相同）：

```sh
docker compose --env-file docker/.env -f docker/compose.yml up -d
```

打开 `http://localhost:8080`，使用上述账号登录。Compose 默认只发布宿主机回环地址；需要局域网访问时，将端口映射改为 `8080:8080`，需要互联网访问时配合 HTTPS 反向代理。

容器启动时先准备数据卷权限，再以 UID/GID `10001:10001` 运行应用。命名卷 `denova-data` 保存 `/data`，其中 `/data/.denova` 是应用数据、`/data/log` 是日志、`/data/.local/bin` 保存按需安装的外部 Agent CLI 二进制，`/data/.gemini`、`/data/.claude`、`/data/.codex`（及已存在时的 `/data/.local/share/keyrings`）保存对应 CLI 凭据。初始化会拒绝上述受管路径为符号链接，确保 `/data/.local/bin` 存在，并仅调整受管目录内文件的属主，保留文件内容和原有权限位，不会递归修改 `/data` 下其他用户目录或跟随符号链接。`DENOVA_DIR` 必须位于 `/data` 内。手动绑定宿主目录时，需要允许初始化修改文件属主；只读挂载或限制 chown 的 NFS/NAS 文件系统需要在宿主机预先设置该 UID 的读写权限，再通过 Compose `user: "10001:10001"` 跳过权限初始化。外部 Project 如需使用，应另外挂载其目录；命名卷不包含未挂载的宿主文件。

镜像默认开启容器沙箱适配（`DENOVA_CONTAINER_SANDBOX=1`）与托管 CLI 目录（`DENOVA_MANAGED_CLI_DIR=/data/.local/bin`），在标准 `docker compose up`（非特权 UID `10001` 与默认 seccomp）下即可运行 Antigravity CLI（`agy`）、Claude Code（`claude`）和 Codex（`codex`），无需 `--privileged`。如需使用外部引擎，可在 **设置 → Agents → 运行时** 中按需从官方源校验下载安装到 `/data/.local/bin`、检查更新或一键更新，并直接通过网页 OAuth 完成登录与退出登录（凭据保存在 `/data` 下，重建容器不丢失），也可在内置终端中使用 `codex`、`claude`、`agy` 快捷预设。后台自动更新仅覆盖已安装的托管 CLI，可在 **设置 → 更新** 中开关；容器已禁用各 CLI 自身后台自更新（`AGY_CLI_DISABLE_AUTO_UPDATE=true`、`DISABLE_AUTOUPDATER=1`），避免与 Denova 托管更新器冲突。

首次启动仅在数据目录没有 `config.toml` 时写入网络监听设置和 bcrypt 密码摘要；已有配置不会被覆盖。账号环境变量只用于首次初始化，之后更改密码应使用应用设置。导入旧数据时，需要确保其用户配置已启用 `allow_lan_access`，并设置 `remote_access_username` 与 `remote_access_password_hash`。不要在容器设置中关闭局域网访问，否则容器端口不可达。

更新容器请拉取新镜像并重建容器，数据卷会保留；不要执行 `down -v`，后者会删除数据卷：

```sh
docker compose --env-file docker/.env -f docker/compose.yml pull
docker compose --env-file docker/.env -f docker/compose.yml up -d
```

回退时将 `DENOVA_IMAGE_TAG` 改为旧版本标签后重新创建容器。应用数据格式可能随版本变化，升级前应备份数据卷；回退镜像不等于回退数据。

## 验证入口

本地和常规 CI 会执行打包脚本单测、容器初始化单测与 Shell 语法检查：

```sh
bash scripts/build-github-release_test.sh
python3 -B -m unittest discover -s docker -p test_entrypoint.py
bash -n docker/smoke-test.sh
sh -n docker/prepare-data.sh
```

真实双架构容器构建和冒烟测试由上述发布工作流在隔离数据卷中执行，不使用开发服务、真实模型配置或真实用户数据。

参考：[GitHub 容器仓库权限与可见性](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)、[Docker 多平台构建](https://docs.docker.com/build/building/multi-platform/)。
