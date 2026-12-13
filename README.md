<p align="center">
  <picture>
    <source srcset="https://raw.githubusercontent.com/cxykevin/alcoh/refs/heads/main/logo/wide140x50d.svg" media="(prefers-color-scheme: dark)">
    <img src="https://raw.githubusercontent.com/cxykevin/alcoh/refs/heads/main/logo/wide140x50l.svg" alt="alkaid0-logo">
  </picture>
</p>

[![GitHub Repo stars](https://img.shields.io/github/stars/cxykevin/alcoh?style=flat&link=https%3A%2F%2Fgithub.com%2Fcxykevin%2Falcoh)](https://github.com/cxykevin/alcoh)
[![GitHub Release](https://img.shields.io/github/v/release/cxykevin/alcoh?include_prereleases&sort=semver&display_name=tag&style=flat)](https://github.com/cxykevin/alcoh/releases)
[![GitHub License](https://img.shields.io/github/license/cxykevin/alkaid0?style=flat&cacheSeconds=100000&link=https%3A%2F%2Fgithub.com%2Fcxykevin%2Falkaid0)](https://github.com/cxykevin/alkaid0?tab=GPL-3.0-1-ov-file)
[![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/cxykevin/alcoh)](https://pkg.go.dev/github.com/cxykevin/alcoh)
[![Build and Package](https://github.com/cxykevin/alcoh/actions/workflows/build.yml/badge.svg)](https://github.com/cxykevin/alcoh/actions/workflows/build.yml)

# alcoh

alcoh 是一个全屏 TUI 的 ACP v2 客户端（类 opencode / Claude Code）。基于纯 Go 实现。默认通过 WebSocket 连接本地 alkaid0 ACP 服务。

alcoh 实现了大部分的 ACP v2 协议内容，因此可以通过命令行访问其它支持 ACP v2 的 Agent。

## 核心特性

- **ACP v2 双 transport**：JSON-RPC 2.0 over stdio 与 WebSocket 双 transport 客户端
- **终端体验**：CJK 宽字符、Markdown / 代码高亮、鼠标框选复制
- **命令面板**：`/` 打开本地与 agent 命令面板；`/settings` 打开本地设置；`/effort`、`/model` 调整推理强度与切换模型
- **服务端配置编辑器**：`/server` 经 alkaid0 扩展 RPC 浏览/编辑服务端配置，编辑即自动保存；模型集合行尾灰字显示模型名，选择模型的键（`SummaryModel`、`TitleModel`、`AgentModel`、`DefaultModelID` 等）行尾灰字提示当前指向的模型，按 Enter 弹出**模型选择框**（候选直接读配置的 `Model.Models`，忽略 `Hide`、不限类型）；`AutoApprove` / `AutoReject` 规则按 Enter 打开带行号、expr 语法高亮与右侧文档栏的全屏 IDE（`Ctrl+S` 保存、`Esc` 取消，窄屏自动隐藏文档栏）；编辑时用与 alkaid0 相同的 expr 引擎实时编译，语法错误与未知函数/变量在出错行的行号标红、底栏按行列提示；有错误时按 `Ctrl+S` 先确认（`Enter` 仍保存、`Esc` 继续编辑）；输入时弹出 nvim 风格补全下拉框（变量/函数按前缀，`ToolCall.`、`Agent.` 后按当前 alkaid0 schema 给字段，`Agent.Color.` 给 RGB 通道，`↑↓` 选择、`Enter`/`Tab` 接受、`Esc` 关闭，候选带说明并使用独立弹层背景色，光标为反显色块）（只适配 alkaid0 后端）
- **新手引导**：启动进入引导（与 `/connect` 向导同义：选服务商 → 填 key → 拉取模型列表 → 选模型 → 推理强度 → 操作教学）（只适配 alkaid0 后端）
- **Shells 面板**：实时查看 agent 启动的终端，活跃 shell 在上、历史 shell 与内容在下（alkaid0 v0.5+）
- **工具调用可读标题**：服务端声明 `alk.cxykevin.top/alkaid0/v0.4` 时，工具调用标题由工具名与关键参数拼出（如 `Edit(src/main.go)`、`Run shell*(serve the app)`、`Search online(golang)`），展开后只显示标题未包含的其余参数（alkaid0 v0.4+）
- **跨平台**：Linux、macOS、Windows Terminal

## 安装

```bash
# Linux
curl -sSL https://alk.cxykevin.top/c.sh | bash
```

```powershell
# Windows
irm https://alk.cxykevin.top/c.ps1 | iex
```

---

### ACP agent

**默认情况下** 程序会连接本地的 Alkaid0。

如果你需要链接其它 agent，必须传入 agent 可执行文件（通过stdio），或通过 `--ws-url` 连接远程 WebSocket agent。
命令参数必须逐项传入，不经过 shell 解析：

```bash
# 在当前目录连接本地 alkaid0
alcoh

# stdio 子进程
alcoh \
  --agent my-acp-agent \
  --agent-arg --stdio \
  --cwd "$PWD" \
  --env API_KEY=value

# 远程 WebSocket agent（如 alkaid0）
alcoh \
  --ws-url 'ws://127.0.0.1:7433/acp?token={token}' \
  --cwd "$PWD"

# 第一个位置参数：本地目录（仍连默认的本地 alkaid0，只改工作目录）
alcoh /home/aaaaa
alcoh ./abc

# 第一个位置参数：远端 alkaid0（默认端口 7433，密钥按需询问并记住）
alcoh 123.45.6.78
alcoh 123.45.6.78:1234
alcoh '{key}@example.com'          # 用户名位置是明文密钥；无路径 → 启动后选目录
alcoh example.com:7433/home/bin    # host:port 之后的整段是对方文件系统路径

# 指定 WebSocket 端点路径（默认 /acp；它不是对方文件系统路径）
# 注意：命令行开关必须写在位置参数之前（Go flag 在第一个位置参数处停止解析）
alcoh --url /acp example.com:7433/srv/app

# One Shot 模式：启动后自动进入会话并发送消息
alcoh --message '帮我实现一个 TCP 服务器'
alcoh -m '你好'
```

### 第一个位置参数（连接目标）

| 写法 | 含义 |
| --- | --- |
| `/home/aaaaa`、`./abc`、`../x`、`~/x` | 本地目录：仍连默认后端，只把会话 cwd 切到该目录 |
| `C:\Users\x`、`\\nas\share` | 本地目录（Windows 路径） |
| `host`、`1.2.3.4` | 远端 alkaid0：默认端口 **7433**，需要访问密钥 |
| `host:1234` | 远端 alkaid0：指定端口 |
| `{key}@host[:port][/路径]` | 用户名位置是**明文访问密钥** |
| `host:port/路径` | `host:port` 之后整段是**对方文件系统路径**（会话 cwd） |
| `ws://host:port[/路径]`、`wss://...` | 显式 scheme（`wss` 走 TLS） |

- 远端路径是**对方文件系统路径**，WebSocket 端点路径固定为 `/acp`，可用 `--url` 改成别的（反向代理等场景）；
- 远端连接没给路径时，启动后先用目录选择器挑对方目录；
- 访问密钥优先取连接串里的内联值，其次读本地 `~/.config/alcoh/conn.keys`（0600）；启动前会做一次 WebSocket 握手预检，**只有认证失败（401/403）才提示重新输入**，网络不通等错误直接报出，不反复索要密钥；验证通过的密钥会被记住。

可用参数：

- `--agent <path>`：ACP agent 可执行文件；与 `--ws-url` 互斥；
- `--agent-arg <arg>`：传给 agent 的单个 argv，可重复；
- `--ws-url <url>`：远程 ACP agent 的 WebSocket 地址（`ws://` 或 `wss://`），token 等认证参数并入 query string；与 `--agent` 互斥；
- `--config <path>`：WebSocket 配置文件路径（默认 `~/.config/alkaid0/config.json`），读取其中的 `server` 段；
- `--host <host>` / `--port <port>` / `--path <path>` / `--key <key>`：覆盖默认 WebSocket 连接的 host/端口/路径/认证 key；
- `--url <path>`：指定连接使用的 WebSocket 端点路径（默认 `/acp`）；只作用于第一个位置参数/默认连接，位置参数里的路径仍是对方文件系统路径；与 `--ws-url` 或 `--agent` 互斥；
- `--cwd <dir>`：新建 ACP 会话的工作目录，默认取 alcoh 进程当前目录（`--workdir` 为别名）；
- `--env KEY=VALUE`：追加环境变量，可重复；
- `--message <text>` / `-m <text>`：**One Shot 模式**——启动后自动进入会话视图并发送该消息，无需手动输入；复用主页预创建会话（无预创建会话时新建）；
- `-s` / `--settings`：不连接任何 ACP agent，直接打开本地设置页（服务端不可用、只想改本地配置时使用）；不能与其他连接参数同时给出；
- `--shutdown-timeout <duration>`：退出时等待 agent 的时长，默认 `2s`；

### 通过 tailnet 直连（内嵌 tslite，不需要虚拟网卡）

> **需要带 `-tags tslite` 构建**：tslite 依赖较大，默认构建只编入占位桩，`--remote-*` 会提示
> “当前二进制未编入 tailnet 直连支持”。要启用该功能，用
> `go build -tags tslite -o alcoh ./cmd/alcoh`（或用同标签的发行版）。

alcoh 内嵌与服务端随行（companion）相同的 `github.com/cxykevin/tslite` 节点：完全跑在用户态
网络栈里，**不创建 tun 设备、不改系统路由、不注册虚拟网卡**。连上 tailnet 后在本地起一个
HTTP 反向代理（含 WebSocket Upgrade，即 7 层转发），把 alcoh 的 WebSocket 流量转发到目标
`alk-*` 实例。默认不连任何 tailnet，只有显式给出下列开关时才启动节点。

```bash
# 启动时检索 tailnet 上所有 alk- 前缀的 alkaid0 实例，TUI 选择器挑一台
alcoh -c

# 直接连指定实例（跳过选择器）
alcoh --remote-instant alk-myhost --remote-key <alkaid0 Server.Key>

# 自建 Headscale + 预认证密钥（不交互登录）
alcoh -c --remote-server https://headscale.example.com --remote-auth tskey-auth-xxxx

# 交互登录：控制台打印登录链接，同时写入配置目录同级的 ts_url.txt
alcoh -c --remote-auth ''
```

- `--remote-instant <host>`：直接连接的 tailnet 主机名（`alk-*`）；与 `-c` 互斥；
- `-c`：启动时通过 tslite 的 local API 列出在线、主机名以 `alk-` 开头的设备，用 TUI 选择器（`↑↓` 选、`Enter` 连、`Esc` 取消）选择；
- `--remote-server <url>`：控制平面地址（自建 Headscale 等），默认官方 Tailscale；
- `--remote-auth <key>`：预认证密钥（`tskey-auth-…`）或登录地址；留空则交互登录；
- `--remote-port <port>`：对方 ACP 端口，默认 `7433`；
- `--remote-key <key>`：对方访问密钥（alkaid0 `Server.Key`），作为 `?key=` 附加到 WebSocket 地址；未给出时复用 `-key`，都没有则交互输入（不回显）并在认证成功后询问是否记住；
- `--remote-timeout <duration>`：等待节点上线的上限（含交互登录），默认 `90s`；
- 登录状态保存在 alcoh 配置文件同目录的 `remote/`，交互登录链接写入同目录的 `ts_url.txt`；
- `--remote-*` 不能与 `--demo` / `--ws-url` / `--agent` / `--url` 同时使用，也不接受位置参数；
- WASM/WASI 目标不支持直连 tailnet（没有系统网络栈）。

### 默认随行服务器与密钥记忆

`~/.config/alcoh/config.json` 的 `remote` 段可保存默认连接参数。命令行未给出对应开关时从这里取；设置了
`hostname` 且启动时没有其它连接目标（位置参数 / `--ws-url` / `--agent` / `--demo`）时，会直接连接它：

```json
{
  "remote": {
    "controlURL": "https://headscale.example.com",
    "trustedDomains": ["headscale.example.com"],
    "loginURL": "",
    "hostname": "alk-myhost",
    "port": 7433
  }
}
```

访问密钥不写进 `config.json`，而是按「控制平面 + 主机名 + 端口」记忆在
`~/.config/alcoh/conn.keys`（0600）。启动时既没有 `-key` / `--remote-key` 也没有记忆时，会提示
手动输入；认证成功后询问是否记住，输入 `y` 保存。

---

## 国际化（i18n）

界面语言按以下优先级确定：**本地配置**（`/settings` 中的「语言」项，持久化到 `~/.config/alcoh/config.json` 的 `language` 字段）→ **环境变量 `ALCOH_LANG`** → **系统 locale**（`LANG`/`LC_ALL`/`LC_MESSAGES`）→ 默认中文。

- 当前支持 `zh`（默认）与 `en` 两种语言；`/settings` 里可随时切换，保存后立即生效
- 翻译表位于 `internal/i18n/en.go`（键为中文原文，缺失条目回退中文）；新增文案只需把用户可见字符串包上 `i18n.T("…")` 并补充英文翻译
- **服务端命令描述的翻译**：服务端声明 `alk.cxykevin.top/alkaid0/v0.4` 私有能力时，命令面板里由服务端下发的命令描述**由客户端负责 i18n**——alkaid0 的命令描述只有英文原文，中文界面查 `internal/i18n/server.go` 的对照表（服务端英文原文 → 中文），未收录的条目（服务端新增命令或改写文案）回退英文原文，英文界面直接用服务端原文。未声明该能力的第三方 ACP 服务端，其描述语言未知，一律原样展示、不做猜测性翻译

---

## 配置

本地客户端设置保存到：

```bash
# Linux / macOS
~/.config/alcoh/config.json
# Windows
%AppData%\alcoh\config.json
```

```json
{
  "version": 1,
  "plugins": [
    {
      "name": "hello",
      "command": "/abs/path/to/alcoh/examples/plugins/hello/hello"
    }
  ]
}
```

---

## 插件系统

alcoh 以**本地子进程 + JSONLines JSON-RPC 2.0 + protobuf payload** 的方式接入前端插件：
插件是独立的可执行进程，由 alcoh 在启动时拉起。

- **协议 schema**：`proto/plugin/v1/plugin.proto`。
- **参考实现**：`examples/plugins/hello`
- **配置**：`~/.config/alcoh/config.json` 的 `plugins`。

---

## 平台支持

| 平台 | 真实 ACP agent | 说明 |
|---|---:|---|
| Linux / macOS | ✅ | pure Go `os/exec` + stdio，或 WebSocket 远程连接 |
| Windows Terminal | ✅ | Windows Terminal VT + stdio，或 WebSocket 远程连接 |

---

## 会话管理

- **主页预创建会话**：进入主页（启动或 `/clear` 返回）时，若服务端公布 `session.delete` 能力，客户端同步预创建一个空会话（不进入会话视图），用它承载 agent 在 `session/new` 后广播的 `config_option_update`，使 `/effort` 与 `/model` 在主页命令面板直接可用。主页直接输入 prompt 回车时复用该会话作为用户的新会话（不删除、不新建）；恢复旧会话、程序退出或预创建会话确无用途时才把它删除，不在服务端残留。
- **会话恢复与删除**：首页选中会话按 `Enter` 恢复（`session/resume`），按 `d` 删除（`session/delete`，仅当 agent 声明对应能力时可用）。
- **恢复后的会话标题**：`session/resume` 只返回会话 ID（不带标题），恢复时状态栏标题取自主页会话列表里 `session/list` 的标题，不会显示 `sess_<id>:<cwd>`；AI 生成新标题后随 `session_info_update` 实时刷新。
- **打断 / 撤回**：会话内按 `Esc` 打断正在进行的 AI 响应（`session/cancel`，与输入框内容无关，清空输入走 `Ctrl+C`）；会话严格 idle 且输入框为空时，0.5 秒内连按两次 `Esc` 打开 `/rewind` 撤回选择器。输入框为空时 `Ctrl+C` 首次提示、2 秒内再次按下才退出。
- **历史回放分页**：恢复会话时服务端只回放活跃分支末尾的一页。正文滚到顶部（`↑`、`PgUp`、`Home` 或滚轮）会继续向更早翻页；折叠思考/工具（`Ctrl+T`/`Ctrl+O`、点击标题）后视口落到已加载内容顶部时也会自动续取一页——即使折叠后正文已不满一屏，更早的历史仍然存在（`session/resume` 带游标，仅当服务端声明 `alk.cxykevin.top/alkaid0/v0.6` 时可用）：加载期间正文顶部显示「正在加载更早的历史…」，期间重复滚动不会重复请求；取回的旧消息按 `messageId` 插到已知消息之前，视口按新增行数补偿、停在原处不跳动；翻到活跃分支最早一条后自动停止。

---

## Shells 面板

agent 经 `run` 工具启动的终端会实时推送到 shells 面板（仅当服务端声明 `alk.cxykevin.top/alkaid0/v0.5` 能力时可用）。输入框为空时按 `↓` 打开面板（服务端支持终端协议即可打开，即使暂时没有任何 shell）：`↑`/`↓` 选择终端、`PgUp`/`PgDn`（或预览区内滚轮）滚动预览内容、`Enter` 全屏预览、`x` 结束后台 shell、`r` 重新拉取（历史段 + 选中终端的最新内容）、`Esc` 退出。

面板分两段展示，**每段内部都是"新的在上"**：

- **上半段：活跃 shell**——正在运行的终端，新启动的排在最上面。输入框下方的 `<n> shell` 徽标与面板标题里的 `n` 都只统计这一段，历史 shell 不计入。
- **下半段：历史 shell**——已结束的终端，**最近结束的排在最上面**，内容保留、可随时回看，数量在面板标题里以 `· history <n>` 单独标注。

每条 shell 占两行：第一行是 `run` 的 reason（无则回退标题 / 终端 ID）与**右对齐的彩色状态**（运行中=蓝、已完成=绿、已终止=黄、失败=红），第二行是启动命令；预览区标题同样右对齐显示状态。面板全部文案（标题、计数、状态、页脚、空状态）都走 i18n，随界面语言切换。

右侧预览是一个按框体尺寸实时重建的 VT 屏幕：长行按框宽**自动换行**、内容铺满整个预览框（含全屏预览），终端文字统一白色，ANSI 控制序列按 VT100/xterm 语义解析。

预览最右一列是滚动条（内容不超一屏时显示为细点线），可回看的历史由屏幕缓冲保留（视口高度 + 最多 400 行）：

- **粘滞**：停留在底部时（含刚打开面板、刚切到该终端）新输出自动跟随；向上滚动后位置保持不动，滚回底部即恢复跟随。
- **切换终端一律回到最底部**：`↑`/`↓` 换选时该终端的预览总是从最新输出开始。

活跃段有两个来源：

- **实时推送**：后台任务（`run` 带 `background`）会推 `alk.cxykevin.top/terminal_update` 的 `start` / `running` / `stop`，行内与预览随之更新（运行期内容由服务端按 60s 周期推送）。
- **主动查询**：前台 `run`（不带 `background`）**不推** `start` / `running`，正在运行的终端只能靠进入会话、打开面板或按 `r` 时调用的 `alk.cxykevin.top/session/terminal/list` 列出来；这类终端在命令结束前服务端不提供内容，结束后随 `stop` 推送与历史给出完整输出。

历史内容有三个来源，互为补充：

- **聊天记录复原（元数据）**：恢复会话时服务端会回放历史 `tool_call_update`，其中的 `run` 工具调用带 `alk.cxykevin.top/terminal_id`，工具参数则以私有 `alk.cxykevin.top/calling_info` 块随 `content` 推送（alkaid0 **不发送**标准 `rawInput`，直播与回放是同一份，见 alkaid0 `docs/acp/extension.md` §4.1）。客户端据此把工具调用与终端对应起来，**用工具参数复原终端的 reason 与命令**——这样即使是服务端只剩持久化副本、只有内容的历史终端，列表也能显示完整两行，而不是只剩 `@temp/run/<n>`。同一终端会被多次调用引用（启动 shell，随后 `wait` / `kill`），只补空字段、且忽略 `wait` / `kill` 的参数，避免用 run id 覆盖真实命令。
- **服务端查询（内容）**：进入会话、打开面板或按 `r` 时调用 `alk.cxykevin.top/session/terminal/history`（`alk.cxykevin.top/alkaid0/v0.6` 能力）取回该会话全部已结束终端，包括服务端重启前结束、内存中只剩持久化副本的条目（响应里带 `restored`）。服务端不支持 v0.6 时静默跳过，面板仅显示本地归档的历史。
- **本地归档**：终端结束时（`alk.cxykevin.top/terminal_update` 的 `stop`，或后台任务结束的 `shell_stop`）把已收到的内容移入历史段，而不是直接丢弃。

终端 ID 与 `run` 工具返回的 run id 是同一个标识（`@temp/run/<n>`，见 alkaid0 `docs/acp/extension.md` §5.4），`tool_call_update` 顶层的 `alk.cxykevin.top/terminal_id` 也用它，因此工具调用与终端内容一一对应。

---

## 客户端命令

以 `/` 开头的输入会弹出命令面板，`Enter` / `Tab` 补全并执行本地命令。未匹配的斜杠命令原样作为 prompt 提交给 agent（按 agent 公布的能力出现）。

- `/alcoh_help`：显示命令帮助（输入框为空时按 `?` 亦可）
- `/connect`：**连接模型服务商向导**——内置服务商模板（DeepSeek / OpenAI / OpenCode Go / Moonshot / GLM / Qwen / S3AI / 自定义）自动预填 base_url，填 API key 后自动调用服务商 `/models` 接口拉取模型列表，选择模型即写入服务端配置（自动分配模型键并设为默认）。仅当服务端声明 alkaid0 扩展能力时可用
- `/clear [on]`：返回主页会话列表并重新拉取列表（无需再按 `r` 手动刷新）；默认先取消正在运行的会话，`on` 不取消直接返回
- `/cd [路径]`：**切换工作区目录**（只影响之后新建的会话，仅主页可用）。无参数打开双栏目录选择器：起点是逻辑根「最近使用」，其右栏依次是本机用户主目录（`/home/<user>`，仅当服务端与本机同机时显示）、系统根 `/`，随后是最近使用目录——系统根是逻辑根的下级目录，左栏留空；进入系统根后左栏变成逻辑根列表，其他目录的左栏是上一级目录的子目录。`↑↓` 选择、`Tab` 切换栏、`Enter` 进入、`←` 上级（系统根回逻辑根）、`s`/空格选中当前目录、`n` 新建文件夹、`/` 跳转路径、`Esc` 关闭。带参数时先经 `fs/read` 确认目标可列举，再直接切换。目录浏览与新建均走服务端 alkaid0 扩展（`fs/read`、`fs/mkdir`，新建时临时开一个以目标目录为 cwd 的会话并在完成后关闭）；最近使用目录直接读写 alcoh 本机的 `dir.history` 文件（按连接 URL 分桶、去重），每次启动都会把当前工作区写入其中；列表同时显示目录与文件（目录黄色、文件普通文字色，只有目录能被回车进入），默认隐藏 `.` 开头的隐藏项，按 `h` 切换显示（`.alkaid0`、`.git` 始终排除）
- `/effort [unset|low|medium|high|xhigh|max]`：设置推理强度。带参数直接经 `session/set_config_option` 写 `thought_level`；无参数弹出水平滑条（←→ 移动、Enter 确认、Esc 取消）。仅当 agent 公布 `thought_level` config 时可用
- `/model [value]`：切换模型。带参数直接经 `session/set_config_option`（`type=id`）写模型；无参数弹出垂直模型菜单（↑↓/滚轮 选择、Enter 确认、Esc 取消）。仅当 agent 公布 `category="model"`（或 `configId="model"`）config 时可用；候选值与当前值均取自服务端公布的 `options`/`currentValue`
- `/settings`：本地设置（`Ctrl+,` 亦可），切换 `colorMode` 等选项并即时保存；随行服务器参数（`remote` 段：控制平面、默认主机、端口、信任域、登录主机）收在第 6 行的「▸ 随行服务器」折叠分组里，`Enter` 展开/折叠；展开后 `Enter` 进入编辑、再 `Enter` 保存、`Esc` 取消，保存即写入 `config.json`（`-s` 离线启动同样可用）
- `/plugins`：本地配置编辑器（复用 `/server` 的配置树面板）——浏览/新增/删除
  `config.json` 的插件条目（name/command/args/dir/env/disabled 等），编辑即
  保存，插件改动重启 alcoh 后生效
- `/server`：服务端配置编辑器，仅当服务端在 initialize 中声明 `alk.cxykevin.top/alkaid0/v0.4` 能力时出现。
  列表行尾以灰字提示模型：模型集合（`Model.Models`）页显示各项模型名，选择模型的键
  （`Agent.SummaryModel`、`Agent.TitleModel`、`Agent.Agents.*.AgentModel`、
  `Model.DefaultModelID`、`Context.EmbeddingModelID`、`Context.SearchSummaryModel`）
  显示其值指向的模型名称（引用不到模型时不提示）
  选择模型的键按 Enter 弹出**模型选择框**：候选项直接读配置文档的 `Model.Models`（与
  `/model` 不同——不查服务端公布的模型列表），**忽略 `Hide`**（隐藏模型一并列出并标注）、
  **不限类型**（LLM / `embedding` / `rerank` 全部出现），每行显示 `键  模型名 — ModelID [类型]`。
  打开时选中当前的引用值，`↑↓`（或滚轮）移动、`Enter` 写回该模型的键、`e` 退回手工输入值
  （需要写入不在 `Model.Models` 里的引用值时使用）、`Esc` 取消；配置里没有任何模型时不弹
  选择框，直接进入值编辑
  Hooks（事件钩子）的三个事件数组（`Hooks.OnCronjobWakeup`、`Hooks.OnUserMessage`、
  `Hooks.OnTaskFinish`）页末尾有「(新增)」行：`Enter` 追加一条空命令并写回整个数组，
  新增行保持选中，再按 `Enter` 即可编辑命令文本；选中某条命令按 `d` 删除并写回整个数组
- `/rewind`：撤回对话到指定消息（仅当服务端声明 `alk.cxykevin.top/alkaid0/v0.6` 且会话中有可撤回的用户消息时可用）。
  `↑`/`↓`（或滚轮）选择目标、`Enter` 确认、`Esc` 取消；列表**自下而上编号**（最近一条是 1 号），
  每条目标占三行（用户原文、该轮 AI 回复、空行）。agent 正在运行时先请求停止（`session/cancel`），
  会话停稳后自动打开选择器（`cancelHandoffWait` 内没停稳则放弃并提示）。确认后发出隐藏命令
  `/__alk_rewind <messageId>`（本地不回显、不走插件 prompt hooks）；服务端撤回结果经
  `alk.cxykevin.top/session/rewind` 广播回来后，正文按该消息截断（消息、工具调用、计划、
  终端卡片与系统提示一并随旧分支移除），被撤回消息的原文回填到输入框，改完即可重发
- `/cron`：查看与删除当前会话的定时任务（仅当服务端声明 `alk.cxykevin.top/cron` 时可用）。
  任务由 AI 通过 `cron` 工具创建；面板每条显示 id、5 段表达式、周期/一次、提示词与下次触发时间，
  `↑`/`↓`（或滚轮）选择、`d`/`x` 取消选中任务、`r` 重新拉取、`Esc` 关闭。删除后自动重新查询列表。
- `/tasks`：查看 **AI 任务列表**（仅当服务端声明 `alk.cxykevin.top/alkaid0/v0.4` 时可用）。
  任务由 AI 通过 `task` 工具编辑虚拟对象 `@task` 维护，服务端把任务 markdown 解析成
  ACP plan entries 后经 `plan_update` 全量推送到客户端；面板可滚动查看完整列表，
  按状态着色：**完成绿色、进行中蓝色、未开始紫色**（取消红色）。
  `↑`/`↓`（或滚轮）逐行滚动、`PgUp`/`PgDn` 翻页、`Home`/`End` 跳到首尾、`Esc` 关闭；
  内容超过一屏时右侧显示滚动条。任务更新（AI 编辑 `@task`）时面板实时刷新。
- `/background [on|off]`：**客户端覆盖指令**，设置会话后台运行模式（仅当服务端声明
  `alk.cxykevin.top/alkaid0/v0.4` 且有活动会话时可用）。无参数显示当前模式；`on`/`off`
  由客户端直接发送服务端 `/background` 命令，**始终不进入消息队列**、不打断当前运行、
  不走插件 prompt hooks。模式由服务端保存（所有客户端断开后会话继续运行），服务端不推送
  模式变化；客户端在进入会话、重连与状态切换时经 `alk.cxykevin.top/session/get_background`
  同步。开启时状态栏的工作指示器使用橙色，默认使用主题蓝。

### 常用快捷键

| 按键 | 作用 |
|---|---|
| `Esc` | 打断 AI 响应 / 空闲且输入框为空时连按两次打开撤回选择器 / 关闭弹窗 |
| `Ctrl+C` | 复制选中文本 / 清空输入 / 连按两次退出 |
| `Ctrl+T` / `Ctrl+O` | 循环切换思考/工具的显示：正常（折叠）→ 全部展开 → 隐藏 |
| 鼠标左键点击思考/工具标题 | 展开/折叠该单项 |
| 鼠标左键点击 subagent 组标题 | 展开/折叠该子代理的全部内容 |
| `d` | 删除会话 |

常用命令和 Claude Code 基本一致，但个别命令有区别。

---

## 新手引导

启动时未指定 backend 参数（走默认 alkaid0 WebSocket 连接）、服务端声明 alkaid0 能力、且 `alk.cxykevin.top/config/get` 返回的配置里没有任何模型（`Model.Models` 为空）时，启动即进入**新手引导**。

引导与 `/connect` 向导**同义**：直接进入连接向导（选服务商模板 → 自动预填 base_url → 填 API key → 自动拉取模型列表 → 选择模型写入 `Model.Models.<n>` 并设为默认 `DefaultModelID`）→ 完成后选**第一个会话的推理强度**（写入本地配置，首个会话激活时自动应用，之后由 `/effort` 管理）→ 基本操作教学 → 完成进主页。向导中按 Esc 可随时跳过剩余步骤。

---

## ACP v2 兼容边界

协议 wire 类型和解码器位于 `internal/acp`。核心 JSON-RPC 和 session 生命周期已接入，未知合法 update、未知 content block 和未知枚举会被保留为 Raw 数据，不会静默破坏连接。畸形 JSON-RPC、无效 response 或 agent 异常退出会产生可诊断 backend error。

客户端当前声明的能力范围以 `ClientCapabilities` 为准。暂未实现的可选 agent→client 服务会收到 JSON-RPC `method not found`，不会伪造成功响应。

---

## 架构

```text
cmd/alcoh/main.go
  ├─ wscfg       默认 WebSocket 连接配置解析（alkaid0/helper 同源规则）
  └─ app
      ├─ term       跨平台终端/raw mode/尺寸事件
      ├─ view/model TUI 与纯状态机
      ├─ plugin     插件宿主：本地进程 + JSON-RPC + protobuf hooks
      │                （internal/plugin，协议见 proto/plugin/v1/plugin.proto）
      └─ acp
          ├─ rpc.go              JSON-RPC envelope 与 ID
          ├─ protocol_types.go   ACP method params/results
          ├─ updates.go          session/update 联合解码
          ├─ transport_desktop.go
          ├─ transport_wasm.go
          └─ client.go            Backend/Session
```

---

## 测试

```bash
go generate ./...
go test ./...
go test -race ./...
go vet ./...
go build ./...
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```
