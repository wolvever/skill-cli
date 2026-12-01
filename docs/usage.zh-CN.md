# skill-cli 使用手册

skill-cli 为智能体与脚本提供统一工具入口：通过配置加载 MCP、OpenAPI 和 HTTP 服务，按需搜索、检查、调用。插件目录独立发布，通用 skill 保持稳定，CLI 通过配置同步和自身升级取得更新。

本文按安装、配置、搜索、调用、认证、升级组织。结构参考 [gcloud CLI 文档](https://docs.cloud.google.com/sdk/gcloud)，不表示命令兼容。当前仍为 alpha；示例域名需要替换成实际部署地址。

## 1. 安装与版本

构建需要 Git 和 Go 1.25+。生成的程序不需要 Go 运行时；stdio 提供方可能需要自己的 Node/Python 环境。

### Bash

```bash
git clone https://github.com/wolvever/skill-cli.git
cd skill-cli
go build -o bin/skill-cli ./cmd/skill-cli
export PATH="$PWD/bin:$PATH"
skill-cli version
```

### PowerShell

```powershell
git clone https://github.com/wolvever/skill-cli.git
Set-Location skill-cli
go build -o bin/skill-cli.exe ./cmd/skill-cli
$env:PATH = "$(Join-Path $PWD 'bin');$env:PATH"
skill-cli version
```

已有仓库直接构建，不必重复克隆。PATH 设置仅影响当前终端。`version` 返回 JSON 版本、平台和架构；`--version` 返回纯文本。

## 2. 快速开始

终端 A 启动本地服务，Bash 与 PowerShell 命令相同：

```bash
go run ./examples/demo-server --listen 127.0.0.1:8080
```

保持服务运行。在终端 B 设置 PATH 后：

```bash
skill-cli config use examples/demo.json
skill-cli --pretty list
skill-cli list demo
skill-cli describe demo.add
skill-cli call demo.add a=2 b=3
skill-cli call legacy.add a=2 b=3
```

这些命令在两种 shell 中相同，不需要变量或 JSON 管道。预期 `ok:true`，`data.structuredContent.sum` 为 `5`。`demo` 走 Streamable HTTP，`legacy` 走旧版 SSE。

服务终端按 Ctrl+C 停止；更新代码后需要重启。体验完成可执行 `skill-cli config unset config_source` 清除保存的默认来源。

## 3. 设置配置

### 本地文件与远程地址

```bash
skill-cli config use examples/demo.json
skill-cli config validate
skill-cli config get config_source
skill-cli config list
skill-cli --config examples/demo.json list
```

配置优先级：显式 `--config` → 保存的 `config_source` → 当前目录的 `skill-cli.json`。本地来源保存为绝对路径，切换工作目录后仍可使用。

远程配置也可作为默认来源：

```bash
skill-cli config use https://plugins.example.com/catalog/v1/config.json
skill-cli list
skill-cli --config https://plugins.example.com/catalog/v1/config.json list
```

这是部署模板。新命令每次下载远程配置，失败时明确报错，不静默回退旧副本。常驻网关只在启动时加载配置，目录更新后需重启。配置下载上限 16 MiB，最长 20 秒；业务调用传入的更短期限同样生效。

来源要求 HTTPS；本机回环 IP 的 HTTP 仅用于测试。来源不允许用户信息、查询参数或片段，不跟随重定向，不携带来源认证。暂不支持受保护配置下载或 BOS 预签名查询 URL；私有分发可先通过现有可信渠道下载到本地。配置内容不应包含秘密。

### 同步本地快照

```bash
skill-cli config sync https://plugins.example.com/catalog/v1/config.json --out plugins.json
skill-cli config use plugins.json
skill-cli config sync https://plugins.example.com/catalog/v1/config.json --out plugins.json --sha256 EXPECTED_HEX
```

`EXPECTED_HEX` 是发布者提供的摘要占位符。摘要针对经过解析、路径规范化和缩进序列化后的配置 JSON，不是原始下载字节。校验/解析失败不覆盖目标；成功后通过同目录临时文件与原子重命名发布。

同步配置不下载规范、不缓存结果。远程配置中的相对 spec 路径解析为来源地址下的绝对 URL。要取得规范快照，请使用导入命令。

### 配置格式

```json
{
  "schema_version": 1,
  "providers": {
    "docs": {
      "type": "mcp", "transport": "http",
      "url": "https://mcp.example.com/mcp",
      "description": "Search product documentation.",
      "keywords": ["documentation", "guide"]
    },
    "api": {
      "type": "openapi", "spec": "./openapi.yaml",
      "url": "https://api.example.com"
    }
  }
}
```

当前支持 `schema_version:1` 或省略字段的旧格式，未知版本及未知字段会拒绝。发布端应维护版本化目录（如 `/catalog/v1/`）和稳定网关契约，不能假定旧 CLI 能理解新格式。

客户端设置保存在 OS 用户配置目录下的 `skill-cli/settings.json`。`SKILL_CLI_HOME` 可切换设置目录用于测试/部署，但不自动隔离系统钥匙串。`config set/unset` 支持 `config_source`、`proxy` 和 `no_proxy`；`config get-value` 是 `config get` 的别名。

### 从 MCP / OpenAPI 生成配置

```bash
skill-cli config import-mcp wiki --url https://mcp.deepwiki.com/mcp --out plugins.json
skill-cli --config plugins.json list wiki

skill-cli config import-openapi pets --spec examples/petstore.yaml --url http://127.0.0.1:8080 --out plugins.json
skill-cli --config plugins.json call pets.getPet --string id=42

skill-cli config import-openapi pets --spec https://api.example.com/openapi.json --url https://api.example.com --out plugins.json --replace
```

远程 spec 的地址是模板。MCP 导入初始化服务并读取目录，确认可用后写入配置，不调用业务操作；支持 HTTP/SSE，stdio 仍需手工配置。OpenAPI 导入下载/读取并验证规范，在配置旁 `.skill-cli-specs/` 保存按内容摘要命名的快照。无效规范不替换现有配置。

重复导入必须用 `--replace`，并保留现有提供方凭据绑定。本地 spec/skill_files 相对配置文件解析。远程配置禁止 stdio/command、凭据命令来源和本地技能文件，避免远程目录直接成为本机代码入口。本地配置仍是可信操作者输入。

## 4. 搜索与检查

```bash
skill-cli list
skill-cli search "documentation" --providers
skill-cli list demo --limit 0
skill-cli list --tools --limit 0
skill-cli search "add" --provider demo --limit 3
skill-cli describe demo.add
skill-cli list --tools --best-effort
```

`list` 和 `search --providers` 只读配置摘要，不连接服务；工具搜索、提供方工具列表和完整契约检查会读取上游元数据。提供方搜索不自动限制后续搜索，需显式传 `--provider`。

搜索采用本地 BM25 词法排序，无模型/数据库依赖；当前没有中文分词或跨语言语义对齐。默认返回 10 个候选，`--limit 0` 不限数量，`--full` 恢复完整描述。缩短输出不会减少上游目录工作。

`--best-effort` 返回 `{items,complete,failures}`，全部提供方失败仍非零退出。目录不完整不能证明某能力不存在；搜索部署文档的工具也不等于部署工具。

## 5. 调用方式

### 简单参数：两种 shell 相同

```bash
skill-cli call demo.add a=2 b=3
skill-cli call demo.echo "message=hello world"
skill-cli call issues.searchIssues query=login limit=2
skill-cli call pets.getPet --string id=42 verbose=true
skill-cli call demo.number_string --string value=1234
```

合法 JSON 数字、布尔值和 null 按原类型解析；其他文本保留为字符串。数字形状的字符串必须用 `--string`，shell 的 `id="42"` 通常会去掉引号，不保证字符串类型。重复字段会报错；`key=value`/`--string` 与显式 `--args` 互斥。点号字段不自动展开为嵌套对象。

### 复杂参数：JSON 文件

```bash
skill-cli call demo.add --args '@args.json'
```

文件内容为 `{"a":2,"b":3}`，保存成无 BOM 的 UTF-8。PowerShell 可把文件参数写为 `'@args.json'`。标准输入仍支持：

**Bash：**

```bash
printf '%s' '{"a":2,"b":3}' | skill-cli call demo.add --args -
```

**PowerShell：**

```powershell
'{"a":2,"b":3}' | skill-cli call demo.add --args -
```

### 复杂 JSON 实例：嵌套对象与数组

简单字段用 `key=value`；嵌套结构优先写入文件，避免 shell 对双引号、空格和特殊字符的处理。下面调用本地 `demo.echo`，原样返回数据，不会创建订单或访问真实客户。

**Bash：**

```bash
cat > nested-args.json <<'JSON'
{
  "message": "订单同步演示",
  "payload": {
    "customer": {"id": "00123", "name": "示例客户"},
    "orders": [
      {"id": "order-1", "items": [{"sku": "book", "quantity": 2}]},
      {"id": "order-2", "items": []}
    ],
    "tags": ["test", "中文", "contains spaces"],
    "dryRun": true,
    "cursor": null
  }
}
JSON
skill-cli --pretty --config examples/demo.json call demo.echo --args @nested-args.json
```

**PowerShell：**

```powershell
$json = @'
{
  "message": "订单同步演示",
  "payload": {
    "customer": {"id": "00123", "name": "示例客户"},
    "orders": [
      {"id": "order-1", "items": [{"sku": "book", "quantity": 2}]},
      {"id": "order-2", "items": []}
    ],
    "tags": ["test", "中文", "contains spaces"],
    "dryRun": true,
    "cursor": null
  }
}
'@
[System.IO.File]::WriteAllText(
  (Join-Path $PWD 'nested-args.json'),
  $json,
  [System.Text.UTF8Encoding]::new($false)
)
skill-cli --pretty --config examples/demo.json call demo.echo --args '@nested-args.json'
```

先按快速开始章节启动 demo。结果中 `data.structuredContent.payload.customer.id` 保持字符串 `"00123"`；`orders`/`tags` 保持数组，`dryRun` 为布尔值，`cursor` 为 JSON null。完整结果也可能包含 MCP 文本内容块。

同一个参数文件也可先验证或生成计划：

```bash
skill-cli --config examples/demo.json call demo.echo --args '@nested-args.json' --dry-run
skill-cli --config examples/demo.json plan demo.echo --args '@nested-args.json'
```

若调用的是有 JSON 请求体的 OpenAPI 操作，应按 describe 的实际结构，把 API 请求体放进调用参数的 `body` 字段。例如 `{"id":"42","body":{"items":[{"sku":"book","quantity":2}],"options":{"notify":false}}}` 是参数结构示意，不是当前 demo 的现成操作。

直接 HTTP 请求则使用 `--body` 而非 `--args`：`skill-cli --config examples/demo.json request rest POST /echo --body '@nested-args.json'`。前者是工具参数对象，后者是直接发送的 HTTP JSON 请求体。

### OpenAPI 与 HTTP

```bash
skill-cli --config examples/demo.json call issues.searchIssues query=login limit=2
skill-cli --config examples/demo.json request rest GET /issues --query query=login --query limit=2
skill-cli --config examples/demo.json request rest POST /echo --body '@body.json' --header X-Mode=demo
```

OpenAPI 操作使用 operationId，缺省时回退成 `get:/path`。JSON 请求体放在参数对象的 body 字段，以 describe 为准。HTTP 的 body 文件可为任意单个 JSON 值；重复 query 会保留同名值。认证头不能通过单次 header 覆盖，配置了操作白名单的提供方禁用原始 HTTP 请求以防绕过。

## 6. 凭据与 OAuth

### 命名凭据

把以下内容保存为 credentials.json：

```json
{
  "credentials": {"work":{"source":"keyring"}},
  "providers": {
    "github": {
      "type":"http", "url":"https://api.github.com",
      "bearer_credential":"work"
    }
  }
}
```

假设 GITHUB_TOKEN 已由可信环境或秘密管理器提供：

```bash
skill-cli --config credentials.json auth set work --from-env GITHUB_TOKEN
skill-cli --config credentials.json auth status work --check
skill-cli --config credentials.json request github GET /user
skill-cli --config credentials.json auth set work --from-env NEW_GITHUB_TOKEN --replace
skill-cli --config credentials.json auth delete work
```

还支持 env 来源和已安装/已登录秘密管理器的 command 来源。命令来源只有 status --check 才执行；就绪不等于上游授权有效。钥匙串不可用时不降级明文。普通钥匙串条目上限 2,560 字节，env/command 上限 64 KiB；OAuth 会话另用分块存储。

新 HTTP 请求重新解析凭据，已打开的流和 stdio 子进程环境需重启更新。删除本地副本不撤销上游令牌。同一 OS 用户下的其他进程仍可能访问系统凭据；CLI 不是隔离边界。

### MCP OAuth

```bash
skill-cli --config examples/oauth.json auth discover feishu
skill-cli --config examples/oauth.json auth login feishu --browser
skill-cli --config examples/oauth.json auth status feishu --oauth
skill-cli --config examples/oauth.json list feishu --limit 10
skill-cli --config examples/oauth.json auth logout feishu
```

支持显式浏览器登录、PKCE S256、本机回调、state/issuer 检查和预请求刷新。普通调用不会弹出授权页面或重放被拒绝操作。登录地址输出到 stderr，结果在 stdout。

会话绑定配置来源/路径、提供方、地址和 OAuth 选项；切换本地快照/远程来源后需重新登录。退出不撤销上游授权。飞书/Linear 公开元数据发现已实测，真实账号授权调用未验证。OAuth 的发现、令牌交换和刷新保持直连，不采用本文的显式代理。

## 7. 参数验证与契约检查

```bash
skill-cli call demo.add a=2 b=3 --dry-run
skill-cli plan demo.add a=2 b=3
```

dry-run 返回 valid:true、invoked:false；plan 还返回完整契约和 contractHash。两者可能连接服务、下载规范或启动 stdio，但不执行业务操作。

**Bash（需要 jq）：**

```bash
plan=$(skill-cli plan demo.add a=2 b=3) || exit 1
hash=$(printf '%s' "$plan" | jq -er '.data.contractHash') || exit 1
skill-cli call demo.add a=2 b=3 --expect-contract "$hash"
```

**PowerShell：**

```powershell
$raw = skill-cli plan demo.add a=2 b=3
if ($LASTEXITCODE -ne 0) { throw $raw }
$plan = $raw | ConvertFrom-Json
skill-cli call demo.add a=2 b=3 --expect-contract $plan.data.contractHash
```

契约变化返回 CONTRACT_CHANGED 且停止操作。该机制不是签名审批、账号证明或远程事务锁。超时/断连后执行结果可能未知，重复有副作用操作前应确认结果。

错误体验：`skill-cli call demo.number_string value=1,234` 返回 TOOL_ERROR 和结构化 INVALID_NUMBER_STRING；改为 `skill-cli call demo.number_string --string value=1234` 即可成功。CLI 不自动修正或重试。

## 8. 代理设置

```bash
skill-cli proxy set http://127.0.0.1:7890
skill-cli config set no_proxy "localhost,.corp.example,10.0.0.0/8"
skill-cli proxy show
skill-cli --proxy http://127.0.0.1:7890 list --tools
skill-cli --proxy= list
skill-cli proxy clear
```

显式 HTTP(S) 代理覆盖配置、规范、普通 MCP/API/网关请求和升级下载；始终绕过 localhost/回环 IP。排除列表支持主机、域后缀、CIDR 和 *。代理 URL 不接受用户名、密码、查询或路径。

无显式设置时沿用 Go 环境代理行为（HTTP_PROXY、HTTPS_PROXY、NO_PROXY）。清除设置不清除 shell 环境变量。保存的 no_proxy 配合显式代理使用。OAuth 保持直连；浏览器、stdio 子程序使用自身代理环境，不自动采用 CLI 保存的设置。

## 9. 常驻网关与缓存

先用现有秘密管理方式，在主机和调用端设置同一个随机 SKILL_CLI_GATEWAY_TOKEN，至少 24 字符。不要在共享终端打印令牌。

```bash
# 可信主机；事先使用 config use 选择配置
skill-cli --catalog-ttl 30s --discovery-concurrency 4 serve --listen 127.0.0.1:7331

# 另一终端，带同一个网关令牌
skill-cli --gateway http://127.0.0.1:7331 list
skill-cli --gateway http://127.0.0.1:7331 call demo.add a=2 b=3
skill-cli --gateway http://127.0.0.1:7331 list demo --refresh
```

网关保留 MCP 会话；公共目录缓存默认关闭，TTL 非零才启用。带凭据、OAuth 和 stdio 的目录仍实时读取。TTL、列表变更通知和 refresh 触发失效；刷新失败不静默使用旧目录。一次性 CLI 不共享磁盘目录缓存。

一个网关对应一个配置与身份；配置/账号变化或连接损坏时重启，没有自动恢复、多租户连接池或完整审批引擎。auth/config/proxy/upgrade 都是在本机管理，不能远程管理可信网关宿主。

## 10. 自身升级

```bash
skill-cli version
skill-cli upgrade --check
skill-cli upgrade
skill-cli upgrade --version v0.2.0
```

v0.2.0 是格式示例，不代表已有该 Release。update 是 upgrade 的别名。检查模式不写文件；只安装更新的稳定版本，不降级。没有后台自动升级；升级后需重启 CLI/网关进程。

来源固定为 GitHub wolvever/skill-cli 的正式 Releases，下载平台原始二进制和 checksums.txt，通过 SHA-256 校验后替换当前文件。Windows 保留旧二进制备份并在安装失败时尝试回滚；其他系统同目录原子替换。不自动提权；符号链接解析到实际文件，包管理器安装建议由原包管理器升级。

当前仓库没有正式 Release，真实检查会返回 UPDATE_UNAVAILABLE。已通过模拟下载、错误摘要不覆盖、版本比较及 Windows 备份路径测试；真实发布下载与运行中二进制替换需正式发布后验证。

新增 tag 发布工作流：稳定 vMAJOR.MINOR.PATCH 标签构建 Linux/macOS/Windows 的 amd64/arm64 二进制，生成校验和后创建 Release。本次没有创建标签或发布版本。SHA-256 不等于发布者签名，无法防御发布账户被攻陷；企业签名、灰度通道和强制升级仍待实现。

## 11. 输出与故障排查

运行结果在 stdout 中为一个 JSON：成功 ok:true，失败 ok:false 并含 error/code/hint，保留可用的上游 data。pretty 只改变缩进。帮助与 --version 为纯文本；诊断和 OAuth 地址在 stderr。MCP 数据可在 structuredContent/content，HTTP 数据在 status/contentType/body。

| 命令或参数 | 用途 |
|---|---|
| config list/get/set/unset/use/validate/sync | 设置管理、来源与快照 |
| config import-mcp/import-openapi | 服务导入与规范快照 |
| version / upgrade --check | 版本查询 / 稳定更新检查 |
| proxy set/show/clear | 显式代理管理 |
| list / list --tools | 提供方 / 跨服务工具目录 |
| describe ID / call ID key=value | 查看参数 / 简化调用 |
| --timeout 30s | 整体业务请求期限 |
| --provider-timeout 10s | 单个服务元数据期限 |
| --discovery-concurrency 4 | 并发发现数，范围 1–32 |
| --max-bytes 16777216 | 输入输出/HTTP/规范等上限，不是总内存上限 |
| --catalog-max-bytes 16777216 | 目录缓存序列化预算 |

| 错误码 | 处理 |
|---|---|
| CONFIG_ERROR | config validate，检查来源、字段与 schema_version |
| INVALID_ARGUMENT | describe 后修正类型；数字字符串用 --string |
| AUTH_REQUIRED / AUTH_FAILED | 检查凭据来源或显式 OAuth 登录 |
| PERMISSION_DENIED | 检查白名单与上游 scope |
| TOOL_ERROR | 查看 data.structuredContent 和 data.content |
| CONTRACT_CHANGED | 重新 plan 并检查变化 |
| CHECKSUM_MISMATCH | 目标未替换，核对来源与预期摘要 |
| UPDATE_UNAVAILABLE | 检查正式平台 Release；源码安装可重新构建 |
| TIMEOUT / 断连 | 先确认业务执行结果，不能盲目重试 |

## 12. 插件发布架构与安全边界

建议流程：离线流水线从 plugin hub 生成版本化配置，发布到 BOS/配置服务；客户端读取目录，通过插件网关访问 API/MCP。通用 skill 只说明稳定命令，不嵌入每个插件的地址、schema 和令牌。

agent 能修改 skill、配置、CLI，甚至另写 HTTP 请求时，本地校验可以被绕过。真正的安全边界在插件网关：独立验证身份、tenant/principal、插件/操作授权、audience/scope、过期时间、路由和限流，并记录审计。不能信任客户端声称“已审批/已验证”。

临时凭据仍为设计阶段，没有内置 broker 协议。建议可信宿主用工作负载身份换取短期、限 scope/audience 的网关令牌，agent 不接触长期 API 密钥。现有 command 来源可以调用已存在的可信取令牌程序，但 CLI 不定义其刷新/撤销协议，也没有部署该服务。

## 13. 支持范围

支持 MCP stdio/HTTP/旧版 SSE 的工具调用，OpenAPI 3.0 JSON/YAML 的标量路径/查询/请求头参数、JSON body 和内部引用，以及直接 HTTP。不支持 Swagger 2、OpenAPI 3.1+、multipart、cookie 参数、外部引用和数组/对象形式的 URL/请求头参数。

GraphQL、gRPC、通用 JSON-RPC、SDK 生成及 MCP 资源/提示词/任务/订阅命令未暴露。OAuth 不支持设备授权、企业扩展、操作者提供的客户端密钥、撤销、代理/私网授权服务器。搜索、schema 校验和契约摘要都不能证明业务意图或权限。

更多：[HTML 手册](expert-guide.html)、[OAuth](oauth.md)、[凭据](credentials.md)、[公共服务](public-mcp-walkthrough.md)、[历史实验](../benchmarks/DISCOVERY-RESULTS.md)。
