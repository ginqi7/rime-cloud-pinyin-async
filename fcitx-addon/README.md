# Fcitx 5 刷新 addon

`cloudpinyinrefresh.cpp` 运行在 Fcitx 5 进程内，负责把 Go helper 写入的新响应通知给当前 Rime 输入引擎。

- 每 25 ms 比较 `cloud_pinyin_async.response` 的文件快照；
- 只有当前有焦点的输入上下文正在使用 `rime` 时，才把私有 `F24` 直接投递给该输入法引擎；
- 事件不进入系统按键流，也不会发给其他应用；
- addon 不执行任何网络请求，Lua processor 仍会校验请求编号、输入、菜单和选择位置。

## 构建

### macOS（Fcitx5-Mac）

编译只需要与已安装 Fcitx5-Mac 内置 fcitx5 版本匹配的 **C++ 头文件**；运行时动态库来自已安装的 Fcitx5.app，包括 `libFcitx5Core`、`libFcitx5Config`、`libFcitx5Utils`。Fcitx5.app 本身不包含头文件，也不需要克隆完整的 `fcitx5-macos` 仓库，只需浅克隆上游 fcitx5 的对应版本：

```bash
version=$(ls "/Library/Input Methods/Fcitx5.app/Contents/lib" \
  | sed -nE 's/^libFcitx5Core\.([0-9]+\.[0-9]+\.[0-9]+)\.dylib$/\1/p' | head -1)
git clone --depth 1 --branch "$version" https://github.com/fcitx/fcitx5.git ../fcitx5-source
FCITX5_SOURCE=../fcitx5-source bash fcitx-addon/build.sh
```

默认输出 `fcitx-addon/dist/libcloudpinyinrefresh.so`。脚本也会尝试仓库同级的 `fcitx5-source` 和 `fcitx5-macos-source/fcitx5`；也可以把 `FCITX5_SOURCE` 指向已有的 fcitx5 源码树（上游源码或 `fcitx5-macos` 中的 `fcitx5` 子模块均可），或用 `FCITX5_APP_CONTENTS` 覆盖 Fcitx5.app 的 `Contents` 目录。头文件版本应与已安装 Fcitx5-Mac 的 fcitx5 版本一致，避免 ABI 不匹配。当前脚本构建本机架构；Apple Silicon 和 Intel 应分别在对应机器上构建。

### Linux（Fcitx 5）

需要 Fcitx 5 开发包（提供 `Fcitx5Core`、`Fcitx5Config`、`Fcitx5Utils` 的 pkg-config 文件和头文件），例如 Debian/Ubuntu 上的 `libfcitx5core-dev`、`libfcitx5config-dev`、`libfcitx5utils-dev`，以及 C++20 编译器和 `pkg-config`：

```bash
bash fcitx-addon/build.sh
```

输出同样为 `fcitx-addon/dist/libcloudpinyinrefresh.so`。

## 安装位置

macOS：

```text
~/Library/fcitx5/lib/fcitx5/libcloudpinyinrefresh.so
~/Library/fcitx5/share/fcitx5/addon/cloudpinyinrefresh.conf
```

Linux：Fcitx 5 默认只搜索系统 addon 目录，没有默认的用户 addon 库目录。推荐安装到系统目录（Debian/Ubuntu 上系统 addon 目录一般为 `/usr/lib/x86_64-linux-gnu/fcitx5`，Arch 上为 `/usr/lib/fcitx5`，可用 `pkg-config --variable=libdir Fcitx5Core` 取得前缀）：

```bash
addon_dir="$(pkg-config --variable=libdir Fcitx5Core)/fcitx5"
sudo install -m 0755 fcitx-addon/dist/libcloudpinyinrefresh.so "$addon_dir/"
sudo install -m 0644 fcitx-addon/cloudpinyinrefresh.conf /usr/share/fcitx5/addon/
```

也可以使用用户目录：把 `.so` 放到 `~/.local/lib/fcitx5/`、`.conf` 放到 `~/.local/share/fcitx5/addon/`，并在运行 Fcitx 5 的会话环境中设置：

```bash
FCITX_ADDON_DIRS="$HOME/.local/lib/fcitx5:<系统 addon 目录>"
```

设置 `FCITX_ADDON_DIRS` 会替换内置的系统 addon 目录，必须同时包含系统 addon 目录，否则其他 addon 会找不到。

addon 通过 `StandardPaths::userDirectory(PkgData)/rime` 定位 Rime 用户目录；Linux 下默认是 `~/.local/share/fcitx5/rime`，macOS 下是 `~/.local/share/fcitx5/rime`。如果 Rime 用户目录不同，需要相应调整。

`cloudpinyinrefresh.conf` 声明了 `core:5.1.21` 依赖。如果在 Fcitx 5 版本更旧的 Linux 发行版上 addon 无法加载，请按本机版本调整该字段后再重新部署。

修改或新增 addon 后需重启 Fcitx 5。动态插件与 Fcitx 5 ABI 相关，升级 Fcitx 5 后应使用匹配版本的头文件和库重新构建。
