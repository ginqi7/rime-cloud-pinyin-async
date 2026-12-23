# Rime Cloud Pinyin Async

为 Rime 提供非阻塞的双源云拼音候选，统一支持 Fcitx 5（Linux 与 macOS 的 Fcitx5-Mac）。

当用户停止输入一小段时间后，独立的 Go helper 会并发查询搜狗和 Google Input Tools。先返回的来源可以先显示，另一路随后合并；断网、超时或过期响应不会阻塞本地输入。

> [!IMPORTANT]
> 启用后，当前尚未上屏的拼音编码（双拼方案下为还原后的全拼）会通过网络发送给搜狗和 Google。介意第三方服务接收输入编码时，请不要启用。完整说明见[隐私说明](#隐私说明)。

## 功能特点

- 网络请求在独立 Go helper 进程内执行，不阻塞 Fcitx 5 / Rime 前端和按键。
- 搜狗、Google 各有一个单 worker 和“最新请求”槽；弱网或 DNS 长时间阻塞时只占用该来源，不停止心跳、不阻塞另一来源，也不堆积网络任务。
- 搜狗与 Google 并发请求，先到结果无需等待另一来源。
- 云候选显示来源标记：`☁搜`、`☁谷` 或 `☁搜谷`。
- 输入、窗口或候选选择发生变化后，旧结果会被丢弃。
- 本地词典、用户词和万象等模型候选优先于同文云候选。
- 选中的云候选可以写入当前方案的 Rime 用户词典。
- 单一云源超时或失效时，另一来源和本地输入仍可继续工作。
- 硬截止（`timeout_ms`）到点后当前请求关闭，迟到结果不再参与。

支持全拼与常规双拼方案（小鹤、自然码、微软等）。双拼查询串由 Lua 从 Rime 当前候选 preedit 中取得：方案通过 `translator/preedit_format` 把输入码显示为全拼即可，rime-frost、rime-ice、万象和标准 rime-double-pinyin 默认都满足，无需额外配置；`preedit_format: []` 的 14 键等方案暂不支持。配置示例以[白霜拼音](https://github.com/gaboolic/rime-frost)为准，其他方案只需把组件补丁合并进对应方案的 `*.custom.yaml`。

## 仓库结构

```text
helper/                 Go 进程外网络 helper（Linux / macOS）
lua/cloud_pinyin_async.lua  Lua processor、translator 与 filter
fcitx-addon/             Fcitx 5 进程内刷新 addon（C++）
examples/               Rime 配置示例
docs/                   架构与文件协议
tests/                  Lua 回归测试
```

## 环境要求

- Fcitx 5，且 Rime 包含 `librime-lua`（部分发行版需要单独安装 librime 的 Lua 插件包）；
- 输入方案通过 `translator/preedit_format` 暴露当前编码对应的全拼（全拼方案天然满足；双拼方案如小鹤、自然码、微软默认满足）；
- 构建 Go helper 需要 Go 1.22+；
- 构建刷新 addon 需要 C++20 编译器；macOS 还需要与已安装 Fcitx5-Mac ABI 匹配的 `fcitx5` 源码，Linux 需要 Fcitx 5 开发包和 `pkg-config`。

已验证环境：macOS 13.3+ Apple Silicon，Fcitx5-Mac 0.3.4 / fcitx5 5.1.21，Go helper 端到端自检通过。Linux 使用同一份 Lua、Go helper 与 addon 源码，暂未在此仓库记录桌面环境实测。

## 构建

### Go helper

```bash
bash helper/build.sh        # 构建本机：helper/dist/cloud_pinyin_async_helper
bash helper/build.sh all    # 交叉构建 Linux/macOS 的 amd64 与 arm64
```

产物是静态单文件（`CGO_ENABLED=0`），不依赖运行时。协议与行为细节见 [`helper/README.md`](helper/README.md)。

### 刷新 addon

macOS（只需与已安装 Fcitx5-Mac 内置 fcitx5 版本一致的 C++ 头文件，不需要完整 `fcitx5-macos` 源码）：

```bash
version=$(ls "/Library/Input Methods/Fcitx5.app/Contents/lib" \
  | sed -nE 's/^libFcitx5Core\.([0-9]+\.[0-9]+\.[0-9]+)\.dylib$/\1/p' | head -1)
git clone --depth 1 --branch "$version" https://github.com/fcitx/fcitx5.git ../fcitx5-source
FCITX5_SOURCE=../fcitx5-source bash fcitx-addon/build.sh
```

Linux（Debian/Ubuntu 示例）：

```bash
sudo apt-get install -y g++ pkg-config libfcitx5core-dev libfcitx5config-dev libfcitx5utils-dev
bash fcitx-addon/build.sh
```

两者都输出 `fcitx-addon/dist/libcloudpinyinrefresh.so`。更多说明见 [`fcitx-addon/README.md`](fcitx-addon/README.md)。

## 安装

Rime 用户目录默认是 `~/.local/share/fcitx5/rime`；如果你的 Fcitx 5 Rime 使用其他目录，请同步调整下面的安装路径、helper 参数与自启服务。

### macOS（Fcitx5-Mac）

```bash
mkdir -p ~/.local/share/fcitx5/rime/lua
mkdir -p ~/Library/fcitx5/lib/fcitx5
mkdir -p ~/Library/fcitx5/share/fcitx5/addon
install -m 0644 lua/cloud_pinyin_async.lua ~/.local/share/fcitx5/rime/lua/
install -m 0755 helper/dist/cloud_pinyin_async_helper ~/.local/share/fcitx5/rime/
install -m 0755 fcitx-addon/dist/libcloudpinyinrefresh.so ~/Library/fcitx5/lib/fcitx5/
install -m 0644 fcitx-addon/cloudpinyinrefresh.conf ~/Library/fcitx5/share/fcitx5/addon/
bash helper/manage-helper.sh install ~/.local/share/fcitx5/rime
```

`manage-helper.sh` 会注册并启动当前用户目录专属的 launchd 登录服务；注销登录服务使用：

```bash
bash helper/manage-helper.sh uninstall ~/.local/share/fcitx5/rime
```

### Linux（Fcitx 5）

Linux 上 Fcitx 5 默认只搜索系统 addon 目录，没有默认的用户 addon 库目录；因此直接安装到系统目录最省事：

```bash
addon_dir="$(pkg-config --variable=libdir Fcitx5Core)/fcitx5"
mkdir -p ~/.local/share/fcitx5/rime/lua
install -m 0644 lua/cloud_pinyin_async.lua ~/.local/share/fcitx5/rime/lua/
install -m 0755 helper/dist/cloud_pinyin_async_helper ~/.local/share/fcitx5/rime/
sudo install -m 0755 fcitx-addon/dist/libcloudpinyinrefresh.so "$addon_dir/"
sudo install -m 0644 fcitx-addon/cloudpinyinrefresh.conf /usr/share/fcitx5/addon/
```

如果不想安装到系统目录，也可以把 `.so` 放到 `~/.local/lib/fcitx5/`、把 `.conf` 放到 `~/.local/share/fcitx5/addon/`，并在运行 Fcitx 5 的会话环境中设置：

```bash
FCITX_ADDON_DIRS="$HOME/.local/lib/fcitx5:<系统 addon 目录>"
```

`<系统 addon 目录>` 即上面 `addon_dir` 的值。设置 `FCITX_ADDON_DIRS` 会替换内置的系统 addon 目录，因此必须同时包含系统 addon 目录，否则其他 addon 会找不到。

使用 systemd 用户服务启动 helper。`~/.config/systemd/user/rime-cloud-pinyin-async.service`：

```ini
[Unit]
Description=Rime cloud pinyin async helper (Fcitx 5)
After=graphical-session.target

[Service]
ExecStart=%h/.local/share/fcitx5/rime/cloud_pinyin_async_helper %h/.local/share/fcitx5/rime
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
```

```bash
systemctl --user daemon-reload
systemctl --user enable --now rime-cloud-pinyin-async.service
```

### 启用配置

配置示例：[`examples/rime_frost.custom.yaml`](examples/rime_frost.custom.yaml)

- 示例按白霜拼音方案名 `rime_frost` 编写；使用其他方案（如 `double_pinyin_flypy`）时，请把内容合并进对应方案的 `*.custom.yaml`；
- 如果目标 `custom.yaml` 不存在，可以把示例复制并按方案名重命名；
- 如果文件已经存在，只合并示例里的三个 `engine` 组件和 `cloud_pinyin_async` 配置，不要覆盖原有主题、词库或按键设置。

仅当目标文件不存在时，示例（以白霜为例）：

```bash
if [[ ! -e ~/.local/share/fcitx5/rime/rime_frost.custom.yaml ]]; then
  cp examples/rime_frost.custom.yaml ~/.local/share/fcitx5/rime/rime_frost.custom.yaml
fi
```

然后在 Fcitx 5 中执行“重新部署”，并重启 Fcitx 5（macOS 重启后若菜单暂时为空，先切换到 ABC 再切回 Fcitx 5）。

## 使用与验证

默认示例行为：

| 行为 | 示例值 |
|---|---:|
| 停止输入多久后联网 | 300 ms |
| 每个来源首轮最多读取 | 5 个 |
| 双源去重后最多显示 | 5 个 |
| 云候选插入位置 | 第 3 位开始 |

安装后可以这样验证：

1. 输入一个本地词库不容易命中的完整拼音，停止输入 0.5 秒左右。
2. 候选中出现 `☁搜`、`☁谷` 或 `☁搜谷`，表示云查询和异步刷新已经工作。
3. 网络请求期间继续输入，确认本地候选和按键没有卡顿。
4. 快速修改原始拼音，确认旧查询结果不会进入新的候选菜单。
5. 选择一个云候选后再次输入，检查候选排序是否体现用户词学习。
6. 输入 `xian`，确认白霜原始首选“先、线”仍在云候选之前。

来源标记含义：

| 标记 | 含义 |
|---|---|
| `☁搜` | 仅搜狗返回该候选 |
| `☁谷` | 仅 Google 返回该候选 |
| `☁搜谷` | 两个来源都返回该候选 |

如果云候选与本地词典、用户词或万象模型候选同文，带云标记的版本会被过滤，并最多进行一轮扩大候选池的补查。

## 常用配置

以下参数位于方案 `custom.yaml` 的 `cloud_pinyin_async` 下：

| 参数 | 示例值 | 说明 |
|---|---:|---|
| `delay_ms` | `300` | 停止输入多久后开始联网 |
| `timeout_ms` | `1200` | 每个来源参与当前请求的硬截止时间；迟到结果会被忽略 |
| `candidates_per_source` | `5` | 每个来源首轮最多读取多少候选 |
| `max_candidates` | `5` | 双源去重后的最终云候选上限 |
| `insert_after` | `2` | 先保留多少个本地候选 |
| `min_input_length` | `2` | 触发云查询的最短拼音长度 |
| `learn_to_user_dict` | `true` | 是否把选中的云候选写入用户词典 |
| `refill_on_duplicate` | `true` | 过滤同文本地/模型候选后是否补查一次 |

完整参数和排序模式见 [`docs/architecture.md`](docs/architecture.md)。

`cloud_pinyin_async` filter 必须放在 `engine/filters` 最前面，或至少位于 `long_word_filter` 等改序 filter 和 `uniquifier` 之前；否则高权重云候选会干扰方案原有的本地排序。

## 隐私说明

### 会发送什么

- 达到 `min_input_length` 且通过防抖后，**当前尚未上屏的拼音编码**（全拼原样；双拼为还原后的全拼）会分别通过 HTTPS 发送给搜狗移动 Web 输入接口和 Google Input Tools。
- 第三方服务会自然获得网络请求所包含的 IP 地址、时间和 User-Agent 等连接信息。
- 两个端点无需本项目提供账号或 API key，但它们不是为本项目承诺稳定性的正式 API，可能随时改变、限流或停止工作。

第三方如何处理数据不由本项目控制，使用前请阅读[搜狗输入法个人信息保护政策](https://shouji.sogou.com/wap/htmls/privacy_policy.html)和 [Google Privacy Policy](https://policies.google.com/privacy)。

### 本项目不会主动发送什么

- Rime 用户词典和本地词库文件；
- 已经上屏的正文、剪贴板内容或应用内其他文字；
- 本地候选列表、最终选择了哪个候选；
- 主题、按键配置或其他 Rime 文件；
- 任何项目自建统计、遥测或分析服务器数据。

### 本机保存什么

- Rime 用户目录会生成 request、response、heartbeat、lock、log 等运行时文件；Fcitx 5 刷新 addon 另有 `cloud_pinyin_async.bridge` 状态文件。请求/响应文件会保留当前编码和云候选，直到被后续请求覆盖或由用户删除。
- helper 日志只记录请求编号、拼音长度、来源状态和耗时，不记录完整输入或候选正文。
- 开启 `learn_to_user_dict` 后，实际选中的云候选会写入当前方案的本地 Rime 用户词典。

输入编码本身也可能包含敏感信息。如果无法接受其被发送给第三方服务，请不要加载这三个 `cloud_pinyin_async` 组件。

## 停用与故障排查

要停用云拼音：从方案中移除三个 `cloud_pinyin_async` 组件及其参数并重新部署，再注销登录服务（macOS 用 `helper/manage-helper.sh uninstall`，Linux 停用并删除 systemd user 服务），最后按需删除已安装文件。

常见问题：

- **完全没有云候选**：确认 helper 正在运行并持续更新 `cloud_pinyin_async.heartbeat`；确认 Lua、helper、addon 的 `.so` 与 `.conf` 安装位置正确；检查最终生成的 `build/<schema>.schema.yaml` 是否包含三个组件；查看 `cloud_pinyin_async.bridge` 状态与日志。
- **helper 没有运行**：macOS 查看 `launchctl print gui/$(id -u)/<label>`（label 可用 `helper/manage-helper.sh` 管理），Linux 查看 `systemctl --user status rime-cloud-pinyin-async.service`；helper 异常退出时登录服务会重启。
- **只有一个来源**：另一端点可能超时、限流或暂时失效，本地输入不受影响。
- **Fcitx 5 升级后失效**：刷新 addon 与 Fcitx 5 ABI 相关，需要使用匹配版本的头文件和库重新构建并复测。
- **双拼没有云候选**：确认方案的 `translator/preedit_format` 能把当前输入转成全拼；`preedit_format: []` 的 14 键等方案暂不支持。

日志位置：Rime 用户目录下的 `cloud_pinyin_async.log`，只记录请求编号、输入长度、来源状态和耗时。

## 实现与开发文档

- [`docs/architecture.md`](docs/architecture.md)：组件边界、请求时序、生命周期与用户词学习边界；
- [`docs/file-protocol-v1.md`](docs/file-protocol-v1.md)：Lua 与 helper 的跨进程文件协议；
- [`helper/README.md`](helper/README.md)：Go helper 行为、构建、运行与回归测试；
- [`fcitx-addon/README.md`](fcitx-addon/README.md)：Fcitx 5 刷新 addon 的构建与安装。

## 致谢

- [Rime](https://rime.im/) 与 [librime](https://github.com/rime/librime)：输入法引擎与扩展基础；
- [librime-lua](https://github.com/hchunhui/librime-lua)：Lua 扩展接口；
- [rime-frost](https://github.com/gaboolic/rime-frost)：本仓库主要配置示例所适配的白霜拼音方案；
- [Fcitx 5](https://github.com/fcitx/fcitx5) 与 [Fcitx5-Mac](https://github.com/fcitx-contrib/fcitx5-macos)：macOS 前端及刷新 addon 接口；
- [rime-wenyun](https://github.com/xing133/rime-wenyun)：搜狗协议研究、云词记忆实践与项目思路参考；
- [librime-cloud](https://github.com/hchunhui/librime-cloud)：Rime 云输入的早期实现；
- 搜狗和 Google Input Tools：云候选来源。

本项目是独立的社区实现，与搜狗或 Google 不存在隶属、授权或官方合作关系。

## 许可

本项目采用 [MIT License](LICENSE)。Fcitx 相关动态链接与其他第三方来源说明见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。第三方项目和服务仍适用各自的许可、服务条款与隐私政策。
