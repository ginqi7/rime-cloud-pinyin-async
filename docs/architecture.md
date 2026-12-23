# 架构与生命周期

## 组件边界

```text
┌──────────────────── Fcitx 5 进程 ────────────────────┐
│ 刷新 addon：观察响应文件并投递私有 F24                │
│ Rime 引擎（librime + Lua）：                          │
│   processor：监听输入、校验刷新、捕获上屏              │
│   translator：把有效响应转换为候选                     │
│   filter：可选，控制云候选插入位置并优先保留已学习词   │
└───────────────────────┬──────────────────────────────┘
                        │ 请求/响应文件协议 + addon 私有 F24
┌───────────────────────▼──────────────────────────────┐
│ Go helper（独立进程，helper/）                        │
│ 防抖、并发 HTTP、来源合并、过期检查、响应 revision、心跳 │
└───────────────────┬───────────────────────┬──────────┘
                    │                       │
             搜狗移动 Web             Google Input Tools
```

网络请求必须位于 helper。Lua 负责 Rime context 和用户词库，因为只有它能可靠判断当前候选菜单以及调用 `Memory:update_userdict`。刷新 addon 只负责进程内通知，不执行网络请求。

## 一次请求的时序

1. 输入更新或候选确认后，processor 确认当前 context 正在组词、已有菜单、当前 segment 带 `abc` 标签且只包含全拼字符。
2. Lua 生成唯一请求编号，把完整原始 `context_input` 和当前尚未确认 segment 的 `query_input` 写入请求文件；不等待网络。`query_input` 为无调全拼：全拼方案等于原始输入，双拼方案由 Rime 当前 preedit 推导（见下文“双拼与全拼转换”）。
3. helper 观察到新请求并开始 `delay_ms` 防抖。期间出现新编号时直接替换 pending 请求。
4. 防抖完成后，helper 把请求分别提交给搜狗和 Google 的单 worker；worker 忙碌时只保留最新 pending 请求，不创建无界任务。
5. 第一个来源完成后，helper 再次读取当前请求编号。仍有效才写入 revision 1；Fcitx 5 刷新 addon 通过轮询响应文件发现更新，向当前 Rime 引擎投递私有 `F24`。
6. Lua 收到刷新后核对请求编号、输入、候选菜单和选择位置，全部一致才刷新未确认组句。
7. 第二个来源在硬截止前完成后，helper 去重合并并发布 revision 2；若内容没有变化则不重复刷新。达到 `timeout_ms` 硬截止时当前请求关闭，未完成来源记为 `deadline`，此后到达的迟到结果不再参与该请求。
8. cloud filter 在其他排序 filter 和 `uniquifier` 之前先缓存一个有界的本地候选窗口，按本地原始顺序保留 `insert_after` 个候选，再插入云候选；同文时只保留非云版本。
9. 首轮双源均结束且过滤重复项造成云候选缺口时，Lua 只补查一次：使用新请求编号、较短防抖和更大的候选池；最终显示仍由 `max_candidates` 截断。
10. 用户选择云候选后，Lua 通过实际上屏文本确认选择，并显式写入当前方案用户词库；被抑制的本地/大模型候选不走云词显式学习路径。

旧 HTTP 任务不直接修改候选菜单。任何响应只有通过“请求编号仍相同”和“当前 Rime context 仍匹配”两层检查后才可见。候选确认不会稳定触发 `update_notifier`，所以 Lua 还会在 `select_notifier` 中重新调度；即使完整输入不变，只要当前 segment 推进，就会为剩余拼音创建新请求。cloud filter 在候选菜单重建过程中运行，此时 `Context.has_menu()` 会暂时为假；filter 因而只校验请求编号、完整输入和当前 segment，不把菜单的瞬时状态误判为过期响应。processor 真正激活响应时仍要求菜单存在。

## 配置语义

| 配置项 | 责任组件 | 语义 |
|---|---|---|
| `delay_ms` | helper | 输入停止多久后开始 HTTP |
| `timeout_ms` | helper | provider 参与当前请求的硬截止；不承诺终止操作系统 DNS 调用 |
| `candidates_per_source` | helper | 每个 provider 最多解析多少候选 |
| `max_candidates` | helper | 双源按文本去重后的总上限 |
| `insert_after` | Lua filter | 先输出多少个本地候选 |
| `min_input_length` | Lua processor | 触发云查询的最短输入长度 |
| `learn_to_user_dict` | Lua processor | 上屏后是否写入用户词库 |
| `refill_on_duplicate` | Lua filter | 过滤本地/大模型重复项后是否发起一次补查 |
| `refill_delay_ms` | helper | 补查防抖时间 |
| `refill_candidates_per_source` | helper | 补查时每个 provider 的候选池上限 |
| `refill_max_candidates` | helper | 补查时双源合并池上限，不是最终显示数量 |

## 双拼与全拼转换

云服务接受无调全拼（如 `nihao`），而双拼方案输入的是双拼编码（如小鹤 `nihc`）。Lua 在 `schedule_context` 计算请求目标时调用 `context:get_preedit()`，截取当前 segment 高亮范围 `[sel_start, sel_end)` 的 preedit 文本；Rime 已对该文本应用方案的 `translator/preedit_format`，因此双拼方案会直接得到全拼（如 `ni hao`）。Lua 将其规范化为：

- `query_input`：去掉音节分隔的无调全拼（`nihao`），写入请求文件并用于响应匹配；
- `query_code`：带音节空格的全拼（`ni hao`），用作云候选学习码和 preedit。

推导结果按原始 `context_input` 与 segment 范围缓存；filter、translator 和刷新校验只读缓存，避免在候选菜单构建期间重入 `get_preedit()`。若当前上下文没有可用的 `get_preedit()`（或范围无效、caret 不在输入末尾），则原样使用原始输入作为 `query_input`，全拼方案行为不变。当前只支持通过 preedit 暴露全拼的方案：`preedit_format: []` 的 14 键等方案暂不支持，需通过其他方式（如 comment 注释）另行适配。

## 组件责任

- `helper/`：Go 编写的进程外 helper，提供可复现构建方式（`helper/build.sh`）、单实例锁、心跳、日志、硬截止和有界并发；不把网络 I/O 放进 Rime 主线程。
- `lua/cloud_pinyin_async.lua`：生成请求、校验响应、处理候选合并/去重/补查、将选中的云候选写入用户词典；不启动任何子进程。
- `fcitx-addon/`：Fcitx 5 进程内刷新 addon；只在当前聚焦上下文使用 Rime 时向该引擎直接投递私有 `F24`，不执行网络请求，不产生全局按键事件。
- `examples/`：Rime 配置示例；安装、日志和故障排查说明见根 README 与各子目录文档。

provider URL、请求解析和合并规则在实现中保持行为一致；修改协议时应同步更新 `docs/file-protocol-v1.md` 与 `helper/` 测试。

## 重复过滤与补查

cloud translator 使用高权重，cloud filter 因而必须位于 `long_word_filter` 等改序 filter 和 `uniquifier` 之前。否则云候选会先改变长词过滤器的基准，例如输入 `xian` 时把“西安、锡安”错误地提到原始本地首选“先、线”之前。

filter 最多预读 50 个本地候选：先按原顺序输出 `insert_after` 个本地候选，再插入云候选，最后继续本地候选。同文云候选在这个窗口内会被标记为 suppressed，不参与显式云词学习；已有的 mixed genuine candidate 仍优先采用用户词版本，其次采用第一个非云版本。

补查不是无限重试：只允许从普通首轮请求进入一次带 `-refill-` 标记的新请求。默认把每源解析量从 5 扩大到 10、双源合并池扩大到 20，然后由 filter 删除本地/大模型重复项并只输出 `max_candidates` 个云候选。若扩大后仍不足，不再联网。

首轮某一 provider 仍为 `pending` 时不补查，避免第二来源本可自然补足却产生额外网络请求。一次完整输入最多产生两轮、每轮两个并发 HTTP 请求。

## Go helper 生命周期

helper 由用户登录服务独立启动：macOS 使用 `helper/manage-helper.sh` 注册的 launchd agent，Linux 使用 systemd user 服务；启动后通过 Rime 用户目录中的 `flock` 锁保证单实例。Lua 不启动进程，采用 6 秒心跳存活窗口，只记录告警，不阻塞本地输入。

主循环每 20 ms 检查请求文件，仅在文件变化时读取内容，并每 2 秒以原子方式写一次心跳；它不执行或等待 HTTP。搜狗和 Google 各有一个长期 worker 和一个可替换的 pending 槽，任一 worker 阻塞时只占用自身，既不阻塞主循环、心跳和另一来源，也不会形成无界任务积压。达到请求硬截止后，当前请求关闭，迟到结果由主循环丢弃。

响应和心跳都通过同目录临时文件加 `rename` 原子替换。每次成功发布新 revision 后，刷新 addon 会在 25 ms 内观察到响应文件变化。

## Fcitx 5 刷新生命周期

刷新 addon 运行在 Fcitx 5 进程内，每 25 ms 比较响应文件快照。只有当前输入上下文有焦点且正在使用 `rime` 时，它才向该引擎直接投递私有 `F24`；没有焦点、已经切换方案或响应为空时安全忽略。addon 不执行网络请求，也不把按键发送给前台应用或系统按键流。

Linux 与 macOS 共用同一份 addon 源码：macOS 针对 fcitx5-macos 的头文件和动态库构建，Linux 使用本机 Fcitx 5 开发包构建。两者都按本机 ABI 分别编译，升级 Fcitx 5 后需重新构建并复测。

## 用户词学习边界

helper 只返回候选文本、拼音和来源，不打开任何 Rime 数据库。Lua 在 commit notifier 中匹配实际上屏文本，然后调用当前 schema 的 `Memory:update_userdict`。

因此：

- Space、数字键和鼠标选择走同一确认路径；
- 未上屏或已经过期的云候选不会写库；
- 关闭 `learn_to_user_dict` 后只关闭扩展的显式写入，不改变方案自身学习行为。

## 失败降级

- 单源失败：使用另一来源。
- 双源失败：不产生云候选，本地菜单保持原样。
- helper 不存在或崩溃：本地输入继续工作；登录服务（launchd / systemd user）负责启动与恢复。
- 用户已继续输入：旧响应丢弃，不尝试强制恢复。
- 前台窗口变化或候选选择已移动：响应可写入状态文件，但不注入刷新事件或不刷新当前组句。
