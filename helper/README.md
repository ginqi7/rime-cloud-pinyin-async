# 跨平台 Go helper（Fcitx 5）

这是只面向 **Fcitx 5**（Linux 与 macOS 的 Fcitx5-Mac）的进程外网络 helper，用 Go 实现。它沿用文件协议 `RIME_CLOUD_V1`，与 `lua/` 和 `fcitx-addon/` 配合使用。

## 职责

- 轮询 Rime 用户目录中的请求文件，按 `delay_ms` 防抖；
- 搜狗和 Google 各有一个长期 worker 和一个“最新请求”槽；任一 worker 阻塞时只占用自己，不阻塞主循环、心跳或另一来源，也不产生无界任务积压；
- 到 `timeout_ms` 硬截止时结束当前请求，此后返回的迟到结果不再参与；
- 按请求编号和最新请求内容做过期校验，按文本合并双源并标记 `SG` / `GG` / `SG+GG`；
- 每 2 秒写一次心跳，每有新候选集合变化时递增 revision 并原子替换响应文件；
- 通过 `cloud_pinyin_async.lock` 的 `flock` 保证单实例；
- 不依赖任何第三方 Go 库，使用标准库完成 HTTPS、JSON、Base64 与并发。

刷新通道由 Fcitx 5 进程内 addon 轮询响应文件完成，helper 不需要发送任何系统通知。

## 文件

```text
helper/
├─ main.go            入口与参数校验
├─ service.go         主循环、发布、心跳、日志、原子写入
├─ request.go         请求文件解析与数值约束
├─ provider.go        单 worker 调度、HTTP 公共逻辑与状态映射
├─ sogou.go           搜狗请求体构造、响应解析与一次有界重试
├─ google.go          Google Input Tools 请求与 JSON 解析
├─ candidate.go       候选合并、去重与签名
├─ response.go        响应文件格式
├─ lock_unix.go       flock 单实例锁
├─ *_test.go          单元测试与进程内端到端回归
├─ manage-helper.sh   macOS launchd 登录服务的安装与卸载
├─ service_regression.sh  macOS 登录服务与单实例回归
├─ build.sh           本机构建与四平台交叉构建
└─ README.md
```

运行时文件与协议定义见 [`../docs/file-protocol-v1.md`](../docs/file-protocol-v1.md)。

## 构建与测试

要求 Go 1.22 及以上。

```bash
cd helper
go test ./...
go test -race ./...
bash build.sh              # 生成本机 dist/cloud_pinyin_async_helper
bash build.sh all          # 交叉构建 Linux/macOS 的 amd64 与 arm64
bash service_regression.sh # macOS：验证 launchd 登录服务与单实例
```

产物是静态单文件（`CGO_ENABLED=0`），不依赖任何运行时或动态库。

## 运行

helper 以 Rime 用户目录绝对路径为唯一参数：

```bash
~/.local/share/fcitx5/rime/cloud_pinyin_async_helper ~/.local/share/fcitx5/rime
```

### Linux（systemd user）

`~/.config/systemd/user/rime-cloud-pinyin-async.service`：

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

如果 Fcitx5 的 Rime 数据目录不是默认值，把两处路径都改成实际目录。

### macOS（Fcitx5-Mac）

把二进制放到 Rime 用户目录并复用现有的 launchd 管理脚本：

```bash
install -m 0755 helper/dist/cloud_pinyin_async_helper ~/.local/share/fcitx5/rime/
bash helper/manage-helper.sh install ~/.local/share/fcitx5/rime
```

## 行为说明

- 请求文件、响应文件和心跳文件的字段与编码完全遵循 `RIME_CLOUD_V1`；数值约束仍为 `delay_ms` 100–3000、`timeout_ms` 200–5000、`candidates_per_source` 1–10、`max_candidates` 1–20。
- 空的 `query_input` 会立即清空响应并取消 pending 请求；旧请求的迟到结果按请求编号丢弃。
- `timeout_ms` 到点后当前请求关闭，未完成来源的状态记为 `deadline`，该时刻及之后到达的结果不再参与合并。
- 响应和心跳都以同目录临时文件加 `rename` 原子替换，读取方不会看到半截内容。
- 日志只记录时间、事件、请求编号、输入长度、来源状态与耗时，不记录完整拼音或候选正文。
