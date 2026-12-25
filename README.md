# GBackup · Google Drive 多服务器备份中心

在一台 VPS 上部署 **控制面板**，在每台要备份的服务器上装一个轻量 **Agent**。面板统一管理计划、查看日志、浏览快照、一键还原；数据由各服务器直接加密压缩后上传到 **Google Workspace 共享云端硬盘**，不经过面板中转。

```
┌──────────── 你的 VPS ────────────┐
│  GBackup 面板 (Docker, :28473)   │◀── 浏览器
│  调度 / 日志 / 快照 / 通知       │
└──────────────▲───────────────────┘
               │ Agent 主动长连接（被备份的服务器无需开放端口）
   ┌───────────┼────────────┐
 服务器 A     服务器 B      服务器 C ──▶ tar | zstd | openssl | rclone ──▶ Google 共享云端硬盘
```

**功能**

- 苹果风格的 Web 面板：大圆角卡片、毛玻璃侧栏、弹簧动效，浅色 / 深色自动跟随系统，手机上是底部标签栏
- **云盘**：像网盘一样浏览 Google Drive 里的备份（图标 / 列表视图、排序、搜索、右键菜单、详情面板），直接下载、还原、删除；顶部是存储空间条，分开显示 VPS 备份和其他文件的占用，还有「按任务占用」和「最大的快照」排行
- 概览页：一句话说明整体状态，下面是存储空间和每个任务近 14 天的成败与下次运行时间
- **AI 运维助手**：填入你自己的 API Key（Claude 或任何 OpenAI 兼容接口），让它查日志、分析失败原因、设计备份方案；所有改动都要你点确认
- 一行命令安装 Agent，安装后自动出现在面板里
- 远程浏览服务器目录，勾选要备份的路径；常用路径和排除规则一键添加
- 备份 MySQL / PostgreSQL，或用自定义命令导出 Docker 里的数据库
- 计划：每天 / 每 N 小时 / 每周 / 手动；保留最近 N 份，旧快照自动清理
- 流式上传：`tar | zstd | rclone rcat`，不占用本地磁盘空间
- 可选 AES-256 加密（openssl），密码只在面板里，Google 看不到内容
- 实时日志、进度、14 天统计图表
- 一键还原到原服务器或另一台服务器（迁移、灾难恢复）；也可以直接从浏览器下载快照
- Telegram / Webhook 通知：失败、成功、服务器离线
- **高可用**：面板可以同时跑在多台 VPS 上，主面板故障时备用面板自动接管

---

## 一、准备 Google Workspace（约 5 分钟）

企业版推荐用 **服务账号 + 共享云端硬盘**：令牌不会过期，不依赖任何个人账号，员工离职也不影响。

1. 打开 [Google Cloud Console](https://console.cloud.google.com)，新建一个项目，在「API 和服务 → 库」中启用 **Google Drive API**。
2. 「IAM 和管理 → 服务账号」→ **创建服务账号**（名字随意，不用授予角色）。
3. 点进服务账号 →「密钥」→「添加密钥」→「创建新密钥」→ **JSON**，下载这个文件。
4. 打开 Google Drive →「共享云端硬盘」→ 新建一个，比如「服务器备份」→「管理成员」→ 把服务账号邮箱（`xxx@项目.iam.gserviceaccount.com`）加为 **内容管理员**。

> 如果你的组织禁止创建服务账号密钥（组织政策 `iam.disableServiceAccountKeyCreation`），需要管理员在 Cloud Console 的「组织政策」里给这个项目放开。
>
> 不想用共享云端硬盘？面板也支持「模拟用户（域范围委派）」：超级管理员在 Admin 控制台「安全 → API 控制 → 全网域委派」中，给服务账号的 Client ID 授权 `https://www.googleapis.com/auth/drive`，备份就会存到指定用户的「我的云端硬盘」。

## 二、在 VPS 上部署面板

### 一键部署和更新（推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/zijin-c/gdrive-backup/main/deploy.sh | sudo bash
```

首次运行会自动安装 Docker、生成端口和密码；以后更新也是运行这一条，配置和数据会保留。程序由 GitHub Actions 编译好，VPS 只下载不编译；加 `--build` 可以改为在本机编译。

### 方式 A：手动用 Docker

```bash
# 1. 把整个 gdrive-backup 文件夹传到 VPS，例如 /opt/gbackup
#    （在本机 PowerShell：scp -r .\gdrive-backup root@VPS_IP:/opt/gbackup）
cd /opt/gbackup

# 2. 配置
cp .env.example .env
nano .env            # 至少改 GB_ADMIN_PASSWORD

# 3. 启动（在 VPS 上从源码编译；不想编译就用上面的一键部署）
docker compose up -d --build
#    国内 VPS 拉 Go 依赖慢的话：
#    docker compose build --build-arg GOPROXY=https://goproxy.cn,direct && docker compose up -d
docker compose logs -f gbackup
```

浏览器打开 `http://VPS_IP:28473`，用 `.env` 里的密码登录。

### 启用 HTTPS（强烈建议）

Agent 令牌和登录密码走 HTTP 是明文传输，有域名的话建议开 HTTPS：

1. 把域名（如 `backup.example.com`）的 A 记录解析到 VPS
2. 编辑 `.env`：`DOMAIN=backup.example.com`，`GB_PORT_BIND=127.0.0.1:28473`
3. 防火墙放行 80、443
4. `docker compose --profile https up -d --build`

Caddy 会自动申请证书。之后通过 `https://backup.example.com` 访问，并在面板「设置 → 面板地址」中填写这个地址。

### 方式 B：不用 Docker

在本机运行 `bash build.sh`（需要 Go 1.25+），把 `dist/gbackup-server-linux-amd64` 传到 VPS：

```bash
apt install -y rclone          # 面板需要 rclone 来列出、下载快照
install -m 755 gbackup-server-linux-amd64 /usr/local/bin/gbackup-server
mkdir -p /var/lib/gbackup
cat > /etc/systemd/system/gbackup.service <<'EOF'
[Unit]
Description=GBackup Panel
After=network-online.target
[Service]
Environment=GB_DATA=/var/lib/gbackup
Environment=GB_ADDR=:8080
Environment=GB_ADMIN_PASSWORD=change-me-please
ExecStart=/usr/local/bin/gbackup-server
Restart=always
[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload && systemctl enable --now gbackup
```

## 三、在面板里完成配置

1. **设置 → Google Drive**：拖入服务账号 JSON → 点「自动检测」选中共享云端硬盘 → 保存 → **测试连接**（会真实写入并删除一个测试文件）
2. **设置 → 加密**（可选）：设置加密密码，**另外找地方保存好**
3. **设置 → 通知**（可选）：填 Telegram Bot Token + Chat ID，或 Webhook
4. **服务器 → 添加服务器**：起个名字，复制安装命令，到目标服务器上用 root 运行：

   ```bash
   curl -fsSL https://backup.example.com/install.sh | sudo bash -s -- --token xxxxxxxx
   ```

   几秒后面板会显示「已连接」。面板所在的 VPS 自己也可以装 Agent 来备份自己。
5. **新建备份任务**：选择服务器 →「浏览服务器」勾选目录 → 选计划 → 保存并立即备份

## 多台面板互为备份（高可用）

在两台或更多 VPS 上各跑一个面板：一台是主面板，其余是备用。备用面板每 3 秒同步一次主面板的配置、任务、运行记录和日志；主面板失联约 1 分钟后，备用面板自动接管，Agent 自动改连，并发送通知。

**启用**：打开「设置 → 高可用」，填两台面板的地址，按提示在两台 VPS 上各运行一条命令。之后在每台服务器上重新运行一次安装命令，把 Agent 升级到 1.1.0 以上。

**再加一台备用**：先确认现有面板都是相同的新版本，然后在「设置 → 高可用 → 添加备用面板」填它的地址，把生成的命令拿到新 VPS 上运行。其他面板会自动更新列表，不用逐台改；Agent 在 10 分钟内获知新地址。以后列表以界面里的为准，`.env` 里的 `GB_PEERS` 只在首次连接时使用。

**移除备用**：在同一页点「移除」，再到那台 VPS 上停掉面板（`cd /opt/gbackup && docker compose down`）。它仍保存着集群密钥和数据副本，不再使用的 VPS 请清理干净。

**工作方式**

- 打开任何一台面板的地址都能使用，备用面板会把请求转发给主面板
- 接管前会先问各台服务器的 Agent：多数 Agent 也连不上主面板才接管。只是两台面板之间网络不通时不会切换，避免同一个任务跑两遍
- 如果没有任何 Agent 连得上备用面板，它无法判断是谁的网络坏了，就不会自动接管；这时打开备用面板的地址，可以输入密码手动接管。所以至少要有一个 Agent **不在**主面板那台 VPS 上
- 正在运行的备份不会中断：数据由 Agent 直接传到 Google Drive，结果会报告给新的主面板
- 有多台备用时按地址排序依次等待，每台多等 20 秒，前一台也坏了才轮到下一台
- 旧的主面板恢复后自动变成备用，不会抢回来；想换回去，在「设置 → 高可用」点「设为主面板」
- 故障前最后几秒内的改动可能来不及同步而丢失

**地址怎么填**：每台面板要有自己的地址，面板之间、以及所有服务器都能访问到。面板之间同步的数据用集群密钥加密，但转发的网页请求和 Agent 的连接不会额外加密，所以请用 HTTPS，或者只在 WireGuard / Tailscale 等内网里用 HTTP。两台 VPS 的系统时间相差不能超过 5 分钟。

**想用同一个域名访问**：用 Cloudflare Tunnel，在每台 VPS 上用同一个 tunnel 令牌各运行一个 `cloudflared`，都指向本机面板。任何一台停机时 Cloudflare 会自动走另一台。

**更新**：在「设置 → 软件更新」里点一次即可，见下一节。

## 更新

打开「设置 → 软件更新」，点「立即更新」。只需要更新主面板：

1. 主面板从 GitHub 下载编译好的程序，校验后重启到新版本，中断几秒钟，正在运行的备份不受影响
2. 新版本在主面板上稳定运行约 1 分钟后，备用面板自动更新到同一版本；当时离线的，恢复后再更新
3. 各服务器的 Agent 在没有任务运行时，从面板下载新程序并重启

新版本连续 3 次没能正常启动时会自动退回旧版本。新程序保存在面板数据目录的 `bin/` 下，不需要给容器 Docker 权限。

**从 1.2.0 或更早的版本升级**：旧版没有这个功能，要手动做最后一次。在每台面板的 VPS 上重新运行 `deploy.sh`（不用带参数，先备用、后主面板），再到每台服务器上重新运行一次 Agent 安装命令。

重新运行 `deploy.sh` 随时可用，它还会更新容器里的系统和 rclone。用 `--build` 在本机编译的面板不支持在界面里更新。

## AI 助手

右下角的蓝色悬浮按钮或 `Ctrl/⌘ + K` 打开聊天窗口，可以放大成大窗口。在「设置 → AI 助手」里配置：

| 接口类型 | 填什么 |
|---|---|
| Anthropic Claude | API Key；模型留空即默认 `claude-opus-5-5`；用代理时填 Base URL |
| OpenAI 兼容 | API Key、模型名、Base URL（以 `/v1` 结尾）。适用于 DeepSeek（`https://api.deepseek.com/v1`，模型 `deepseek-chat`）、通义千问、Kimi、OpenRouter、OpenAI 等支持 function calling 的接口 |

填好 API Key 后点开「模型」，会自动列出这个 Key 可用的模型，也可以手动填写。填完点「测试」。助手能做的：

- 查询服务器、任务、运行记录、日志、云端快照、云盘空间占用，浏览在线服务器的目录（只读）
- 分析失败原因并给出修复命令；运行详情里失败的记录有「让助手分析原因」的链接
- 设计备份方案：它会先看服务器上有什么目录和数据库工具，再给出建议
- 需要改动时（运行、新建或修改任务、暂停、删除、还原），它会提出一张**确认卡片**，你点了才执行；新建和修改会先打开编辑器让你检查

API Key 只保存在面板服务器上，所有模型调用都由面板服务端发起，浏览器拿不到 Key。对话记录只保存在你当前浏览器里。使用 Claude 时，支持的模型会自动开启服务端拒答回退（refusal fallback）。

## 日常操作

| 想做什么 | 在哪里 |
|---|---|
| 看最近备份是否正常 | 概览页 |
| 看云盘还剩多少空间、谁占得最多 | 云盘页顶部的存储条，或侧边栏底部 |
| 找到某个快照下载 / 还原 / 删除 | 云盘页：双击进入文件夹，单击文件看详情，右键有快捷菜单 |
| 搜索云盘里的文件 | 云盘页的搜索框，默认搜索整个云盘的文件名和文件夹名，也可以切换成只搜当前文件夹。多个关键词用空格隔开；不搜文件内容和回收站 |
| 把电脑上的文件或文件夹存到云盘 | 云盘页 →「上传文件」/「上传文件夹」，或直接拖进文件列表。文件夹会保留目录结构，同名的旧文件放进回收站；这是手动上传，不会定时同步 |
| 重命名、移动、复制、删除 | 云盘页右键文件（手机上点一下文件）。遇到同名会先问：两个都保留、替换还是跳过，被替换的旧文件放进回收站。备份任务正在用的文件夹不能改名 |
| 一次处理多个文件 | 按住 Ctrl 或 Shift 点选，或点工具栏的 ✓；手机上长按文件。选好后可以打包下载（ZIP）、移动、复制或删除 |
| 不下载直接看 | 双击图片、PDF、文本和日志、视频或音频（手机上点一下）。图片可以用方向键或左右滑动翻页；文本只显示前 512 KB；视频能不能放取决于浏览器支持的编码 |
| 用键盘操作云盘 | 方向键选择，Enter 打开，F2 重命名，Delete 移入回收站，Backspace 返回上一级，Ctrl+A 全选，Esc 取消 |
| 手动备份一次 | 任务详情 →「立即备份」 |
| 看某次运行的日志 | 运行记录 → 点击任意一行 |
| 还原 | 任务详情 → 云端快照 →「还原」，可选新目录或覆盖原位置，也可以选另一台服务器 |
| 下载快照到电脑 | 任务详情 → 云端快照 → 下载按钮 |
| 暂停定时计划 | 任务详情右上角的开关 |

**上传下载与网络**：网页上的上传和下载都经过面板那台 VPS 中转（浏览器 ⇄ 面板 ⇄ Google Drive），定时备份则由各服务器直接传到 Google Drive。

- 上传大文件时每片 16 MB、同时传几片，断网后自动重试没传完的分片。上传期间不要关闭页面
- 上传文件夹或多个文件时，16 MB 以下的文件会打包成批上传（每批最多 100 个或 16 MB），再由面板拆开、一个个存进 Google Drive。最多 4 批或 4 个文件同时传，其中超过 16 MB 的大文件最多 3 个。一批传到面板后马上接着传下一批，不用等它存进 Google Drive；面板同时存 4 批，其余排队，一次上传最多有 8 批在途（约 128 MB 临时空间）
- 上传期间可以继续添加文件，会排队接着传
- 用电脑上的 Chrome 或 Edge 通过 HTTPS 打开面板时，32 MB 以上的文件用 4 条连接下载，断线后自动续传。下载期间不要关闭页面
- 分享页下载超过 512 MB 的文件，或带提取码的 32 MB 以上文件时，也用 4 条连接（同样需要电脑上的 Chrome 或 Edge）
- 其他情况由浏览器自己下载，支持断点续传，也可以用 IDM、aria2 等多线程工具，每个 IP 最多同时 8 条连接
- **让 Cloudflare 缓存分享文件**（访客离服务器远时很有用，免费版即可）：在域名的 Caching → Cache Rules 新建规则，条件选 URI Path、wildcard、`/s/*/file`，动作选 Eligible for cache，Edge TTL 选「Use cache-control header if present, bypass cache if not」；再到 Caching → Tiered Cache 打开 Smart Tiered Cache。只缓存没有提取码、512 MB 以内的分享文件，最多 1 小时，所以取消分享后，拿到过文件地址的人最多还能下载 1 小时
- 打包下载边读边传，不占面板硬盘，但不能断点续传；同时最多两个，每个最多 20000 个文件
- 文件列表里的照片显示小缩略图，点开大图才下载原图。缩略图由面板生成，保存在数据目录的 `cache/thumbs`（约 200 MB 以内，可以随时删除）
- 再次打开云盘文件夹时先显示面板记住的内容，再向 Google Drive 核对
- 列目录、新建文件夹、移动文件、删除等小操作共用一个常驻的 rclone，不用每次重新登录 Google。它约占 50 MB 内存，10 分钟没有操作就自动退出；内存很小的 VPS 可以设 `GB_RCLONE_DAEMON=off` 关掉

**Agent 常用命令**（在被备份的服务器上）：

```bash
systemctl status gbackup-agent
journalctl -u gbackup-agent -f      # 实时日志
gbackup-agent uninstall             # 卸载（云端备份保留）
```

## 不依赖面板手动恢复

面板和 VPS 全都没了也能恢复：在 Google Drive 共享云端硬盘里找到 `GBackup/服务器名/任务名/` 下的文件，下载后：

```bash
# 未加密
zstd -dc 文件.tar.zst | tar -x -C /恢复目录
# 加密（会提示输入加密密码）
openssl enc -d -aes-256-cbc -pbkdf2 -iter 100000 -in 文件.tar.zst.enc | zstd -dc | tar -x -C /恢复目录
# 校验完整性
sha256sum 文件  # 与同名 .sha256 文件对比
```

数据库导出文件在归档的 `_databases/` 目录：
- MySQL：`mysql < mysql-xxx.sql`
- PostgreSQL 单库：`pg_restore -U postgres -d 库名 pg-xxx.dump`；全部：`psql -U postgres -f pg-all.sql`

## 备份面板自身

面板的全部数据（配置、服务账号密钥、加密密码、运行记录）都在 `./data`（Docker）或 `/var/lib/gbackup` 里。建议给面板所在的 VPS 也装一个 Agent，建一个任务备份这个目录，并开启加密。

## 项目结构

```
cmd/server/      面板服务端（Go，内嵌 Web UI 和 Agent 二进制）
  cluster.go     多台面板的数据同步与自动切换
  ai.go          AI 助手：服务端工具循环（Claude 用官方 anthropic-sdk-go，其他走 OpenAI 兼容接口）
  web/           前端：原生 JS，无构建步骤、无 CDN 依赖
  install.sh     Agent 一键安装脚本模板
cmd/agent/       Agent（Go，单文件静态二进制）
internal/proto/  两端共享的数据结构
Dockerfile, docker-compose.yml, Caddyfile, build.sh
```

**环境变量**：`GB_DATA` 数据目录 · `GB_ADDR` 监听地址 · `GB_ADMIN_PASSWORD` 初始密码 · `GB_PUBLIC_URL` 对外地址 · `TZ` 时区 · `GB_NODE_URL` / `GB_PEERS` / `GB_CLUSTER_SECRET` / `GB_CLUSTER_ROLE` 高可用 · `GB_RCLONE_DAEMON=off` 不使用常驻 rclone · `GB_DEV_REMOTE` 开发用，把备份写到本地目录而不是 Google Drive

## 关于存储空间

- 使用**共享云端硬盘**时，Google 不给单个共享云端硬盘设容量上限，它用的是整个 Workspace 组织的共享存储池，所以面板显示的是「备份占用」，没有「共 X TB」
- 使用**模拟用户**时，显示的是该用户的配额（已用 / 总量 / 回收站）
- 空间统计会缓存 2 分钟，备份完成或删除文件后自动刷新，也可以点「刷新」

## 安全说明

- Agent 只会主动连接面板，被备份的服务器不需要开放端口
- 每台服务器有独立令牌，可随时在面板中重新生成或删除
- 服务账号凭据通过环境变量传给 rclone，不会写入 Agent 所在服务器的磁盘；不过 Agent 执行任务时确实持有它。如果某台被备份的服务器不可信，建议为它单独建一个共享云端硬盘和服务账号，再部署一套面板
- 登录有失败次数限制；会话 Cookie 是 HttpOnly 的
- AI 助手只有只读工具可以直接执行，所有改动都必须经你在界面上确认；它看不到 Agent 令牌、服务账号密钥和加密密码

## 致谢

界面图标来自 [Phosphor Icons](https://phosphoricons.com)（MIT License）。
