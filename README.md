# nvt

Node.js 版本管理器，基于 GoLang  
通过流转发(shim) `node`、`npm`、`npx` 可执行文件而不是软链接

工作流程:
```
命令(node --version) -> nvti -> 真实 node/npm/npx 可执行文件
```

## 构建

```bash
make            # 当前平台 -> bin/<os>/<arch>/
make linux-arm64
make test
```

卸载原有的 Node.js 并将产物 `node`、`npm`、`npx`、`nvt` 添加进 PATH 即可使用

## 用法

```bash
Usage: nvt <command> [flags]

Node.js version manager

Flags:
  -h, --help       Show context-sensitive help.
  -v, --version    Show the nvt version

Commands:
  install (i) <version> ... [flags]
    Install Node.js versions (latest, lts, 22, v22.1.0)

  uninstall (ui,remove,rm) <version> ... [flags]
    Uninstall Node.js versions

  use (u) <version> [flags]
    Set the default Node.js version

  list (ls) [flags]
    List installed versions

Run "nvt <command> --help" for more information on a command.
```

例如:
```bash
nvt install latest      # 也可以是 lts、22、v22.1.0
nvt install 20 22       # 一次安装多个
nvt use 26.5
nvt use lts
nvt list
nvt uninstall v20.11.0
nvt ui 22
```

```bash
node app.js
node --nvt-use 22 app.js # 临时指定版本
npm install express
npx cowsay hi
```

### 项目版本 `.node-version`
优先级：`--nvt-use` > `.node-version` > `config.json` 中的默认版本

- `.node-version` 里的版本不可用时静默回退到默认版本  
- `--nvt-use` 不可用时会直接报错

### 通过 `nvt` 执行 node/npm/npx

```bash
nvt node app.js
nvt node --nvt-use 22 app.js
nvt npm install express
nvt npx cowsay hi
```

`nvt node/npm/npx` 与对应的 shim 行为一致，同样支持 `--nvt-use` 和 `.node-version`。

### 版本字符串模糊匹配规范
```
26          26.5        26.5.11      =26
>26         >=26        <26          <=26.11.*
26.5.*      >=20 <22    20 || 24     ^20
~26.5       20.11 - 22  !=20.11.1    *
```

## 安装目录
| 平台 | 目录 |
| --- | --- |
| Windows | `%LOCALAPPDATA%\nvt\`（无则回退 `%APPDATA%\nvt\`） |
| Linux / Unix | `$XDG_DATA_HOME/nvt/` 或 `~/.local/share/nvt/` |

```
nvt/
├── config.json
└── node_versions/
    ├── v20.11.0/
    └── v22.1.0/
```

## Termux / Android 平台
自动识别并从 `termux.dev` 拉取最新的 Node.js 包

## 镜像
```bash
export NVT_NODE_MIRROR=https://npmmirror.com/mirrors/node
```
Termux 源可用 `NVT_TERMUX_MIRROR` 覆盖

## 代理

```bash
nvt --proxy http://127.0.0.1:7890 install latest
nvt --proxy socks5://127.0.0.1:7891 install latest
```

协议前缀自动识别：`http://`、`https://`、`socks5://`、`socks5h://`  
不带协议时按 HTTP 代理处理 

环境变量：  

```bash
export NVT_PROXY=socks5://127.0.0.1:7891
```

优先级：`--proxy` > `NVT_PROXY`，未设置时 HTTP 代理沿用  
`HTTPS_PROXY`/`HTTP_PROXY`，`ALL_PROXY` 为 socks5 时也会使用  
SOCKS5 支持 `socks5://user:pass@host:port`  

## 生成式 AI 使用说明
- SubQ Savant 1.4 `> 30%`  
- DeepSeek v4.1 flash 1017 `> 60%`