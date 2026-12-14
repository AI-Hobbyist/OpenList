# ModelScope 可选存储接入计划书

**持续目标（2026-12-14）** 在 OpenList 添加存储时用下拉框选择 model 或 dataset，以原生 Go 只读挂载公开仓库，构建与运行均无需 Python。下载首跳 302，正文由上游直传。用户确认本轮跳过私有仓库，下文涉及令牌和私有签名的内容留待后续，暂不提供令牌配置。

**阶段 1 · 公开接口 PASS** 匿名 GET 验证 Qwen/Qwen2.5-0.5B 与 AI-ModelScope/alpaca-gpt4-data-zh。两者 Git HTTP info/refs 的 symref 均指向 master。数据集省略版本返回业务码 10020000400，指定版本后 PageSize=1 返回 Data.Files 一项及 TotalCount=5。模型 README.md、model.safetensors 请求字节 0–15 均为 206。数据集 README.md 返回 200 全文，train.csv 经 302 到 cdn-lfs-cn-1.modelscope.cn 后返回 206。跨网络及签名有效期未验证。私有验证 SKIPPED。

## 当前版本使用方法

在「管理 → 存储 → 添加」选择 ModelScope。每个挂载选一种仓库类型，版本留空自动读取默认分支。根目录使用以 / 开头的仓库内路径。以下示例可以同时使用。

| 挂载路径 | repo_type | repo_id | root_folder_path |
| --- | --- | --- | --- |
| /模型 | model | BAAI/bge-m3 | / |
| /训练集 | dataset | AI-ModelScope/alpaca-gpt4-data-zh | / |

只支持匿名可读仓库。启用存储签名可限制通过 OpenList 获取链接，公开源文件仍可直接访问。客户端须能访问 ModelScope 及其 CDN。标准下载不经过 Web 代理，也不转发客户端查询参数，强制代理入口返回 403。是否支持续传取决于上游文件响应。禁用挂载即可停止通过 OpenList 提供该目录。

**后续私有仓库验证（本轮跳过）。** 客户端跟随 302 时无法继承 OpenList 服务端使用的认证头。如果上游只返回需鉴权的文件流，且没有可独立访问的临时下载地址，该类文件就无法满足纯 302 要求。

## 一、挂载方式

每个挂载对应一个仓库及其可选子目录。模型与数据集共用一个驱动，可以同时挂载多个实例。未添加存储时不发起 ModelScope 请求，也无需安装 Python SDK。

| 管理项 | 规则 | 示例 |
| --- | --- | --- |
| 挂载路径 | 沿用 OpenList 的存储路径和访问权限 | `/模型/Qwen`、`/数据集/训练集` |
| 仓库类型 `repo_type` | 必选，枚举 `model` 或 `dataset` | `model` |
| 仓库标识 `repo_id` | 必填，严格限定两段 `组织或用户/仓库名`，不接受任意 URL | `Qwen/Qwen2.5-0.5B` |
| 版本 `revision` | 留空时查询上游默认分支，显式版本需验证上游支持情况 | `master` |
| 根目录 `root_folder_path` | 复用 `driver.RootPath`，默认 `/`，仅展示其下内容 | `/weights` |
| 访问令牌 `token` | 留空为匿名访问，私有仓库使用有读取权限的令牌 | 管理端密文输入，日志和错误信息脱敏 |

公开挂载示例：选择「模型」，填入上表仓库标识，保留默认根目录与空令牌。私有挂载示例：选择「数据集」，填写组织和仓库名、只读令牌，并将挂载路径权限限制到指定用户。令牌代表挂载账号，访问者仍须通过 OpenList 的路径权限和下载签名检查。私有目录不得因添加令牌而自动开放给访客。

首版不做上传、删除、改名、仓库搜索、数据集行查询或模型推理。数据集按版本库中的实际文件展示，外部数据源不自动展开。

## 二、拉取包含子模块的源码

参考子模块 [AI-Hobbyist/modelscope](https://github.com/AI-Hobbyist/modelscope/tree/b4e192490121dd800df525c114c55a77649e01ed) 位于 `references/modelscope`。按本地情况选择以下一种方式。

**首次克隆**时，先克隆主仓库，再拉取指定的参考子模块。此方式只需访问 GitHub。

```bash
git clone --branch main https://github.com/AI-Hobbyist/OpenList.git
cd OpenList
git submodule update --init -- references/modelscope
```

**已有主仓库**时，在 OpenList 根目录执行以下命令。切换分支前先保存主仓库和子模块中的本地修改。

```bash
git switch main
git pull --ff-only origin main
git submodule sync -- references/modelscope
git submodule update --init -- references/modelscope
```

**核对版本**时，在 OpenList 根目录运行以下命令。

```bash
git submodule status -- references/modelscope
git -C references/modelscope rev-parse HEAD
```

子模块状态行以空格开头表示与主仓库记录的提交一致，`-` 表示尚未初始化，`+` 表示版本不同。本计划参考的提交为 `b4e192490121dd800df525c114c55a77649e01ed`。日常同步以主仓库记录的版本为准，无需在子模块内单独执行 `git pull`。

**可选：完整递归克隆。** ModelScope 自身还包含 `data/test` 测试数据子模块，需要访问 `www.modelscope.cn`。如需该测试数据，可在新目录中使用以下命令，已有仓库则在根目录执行 `git submodule update --init --recursive`。

```bash
git clone --branch main --recurse-submodules https://github.com/AI-Hobbyist/OpenList.git
```

若递归拉取在 `references/modelscope/data/test` 遇到 403，可进入已经克隆的 OpenList 目录，按上面的步骤只初始化并核对 `references/modelscope`。阅读 SDK 源码和开发 OpenList 驱动均不需要这份测试数据。

## 三、接口依据与目录读取

该版本的 `modelscope/hub/api.py` 和 `modelscope/hub/file_download.py` 将主要逻辑委托给 `modelscope-hub`。以下接口依据 [modelscope-hub 0.7.3](https://pypi.org/project/modelscope-hub/0.7.3/) 的 `_legacy_api.py` 和 `constants.py` 整理。当前云端代理拒绝连接 `modelscope.cn`，以下为 SDK 源码依据，尚待真实仓库验证。

以 `https://modelscope.cn/api/v1` 为固定前缀，`{id}` 表示分别编码后的两段仓库标识。

| 操作 | GET 路径 | 参数与处理 |
| --- | --- | --- |
| 模型目录 | `/models/{id}/repo/files` | `Revision`、`Recursive=False`，非根目录传 `Root` |
| 数据集目录 | `/datasets/{id}/repo/tree` | 在目录参数上增加 `PageNumber`、`PageSize`，从第 1 页开始，验证非递归分页 |
| 模型文件 | `/models/{id}/repo` | `Revision`、`FilePath` |
| 数据集文件 | `/datasets/{id}/repo` | `Revision`、`FilePath` |

1. 初始化时校验配置、解析版本、试读挂载根目录。匿名请求不附认证信息。私有请求先验证 Bearer 令牌，旧接口如需兼容 SDK 的 `m_session_id` Cookie，仅向固定的 ModelScope HTTPS 主机发送。
2. 列目录时只取当前层，兼容 `Data` 数组和 `Data.Files`、`Data.files`。检查 HTTP 状态与业务错误，区分空目录、权限不足、版本不存在和上游异常。数据集按总数或末页结束，针对重复页、无进展及取消请求设置退出条件。
3. SDK 标记模型列表达到 3000 项时可能被静默截断。按子目录查询减少截断。单层仍达到上限时明确提示可能不完整，未经验证不得缓存为完整结果。
4. 将上游路径、类型、字节数、修改时间及可用的 SHA-256 映射到 OpenList 对象。列举和下载共用同一版本与路径解析逻辑。拒绝越出挂载根的路径，保留中文、空格、加号、百分号和井号，查询参数只编码一次。
5. 按挂载实例隔离缓存。更换令牌、仓库、根目录或版本时清除旧目录和链接。对 429 按上游提示限次退避，认证失败不循环重试。

## 四、302 下载流程

| 场景 | 服务端动作 | 客户端结果 |
| --- | --- | --- |
| 公开仓库 | 构造无令牌的文件 GET 地址，交给 OpenList 下载处理器 | 首跳 302，后续由上游直接响应或继续重定向 |
| 私有仓库，有临时地址 | 服务端鉴权获取单文件短期签名 URL，验证目标后原样交给下载处理器 | 首跳 302，无 ModelScope 登录态的客户端可直接读取 |
| 私有仓库，仅返回认证流、登录页或无效地址 | 关闭上游响应并返回明确错误，记录脱敏原因 | 不签发无效 302，不转发文件流，不泄露令牌 |

私有地址获取优先使用上游正式的签名接口。若下载接口自身重定向，服务端禁用自动跟随，读取响应头中的 `Location`。先验证 HEAD 与 GET 是否一致，必要时使用流式 GET 读取响应头并立即关闭响应体。禁止把管理令牌放入 URL、返回头或浏览器 Cookie。仅允许经过验证的 HTTPS 下载域名，拒绝用户信息、内网目标、非预期端口和登录跳转。若链接绑定服务端 IP 或依赖额外请求头，按不可直连处理。

签名 URL 在有效期内相当于临时读取权限。首版不跨请求复用私有链接，验证 OpenList 链接缓存和并发合并行为。响应使用 `no-store`，避免记录完整签名参数。过期后由客户端重新请求 OpenList 签发。已发出的链接可能持续有效至上游过期，管理文档应说明这一限制。

### 与 OpenList 的衔接

- 在 `drivers/modelscope/` 增加 `meta.go`、`driver.go`、`client.go` 和测试，使用 `op.RegisterDriver` 注册，在 `drivers/all.go` 引入。实现 `driver.Meta` 和 `driver.Reader`，设置 `NoUpload`，不实现写接口。
- `Link` 返回只含可直接访问 URL 的 `model.Link`。复用 `server/handles/down.go` 的 `Down → fs.Link → redirect` 路径，保持现有鉴权顺序。检查 `internal/op/fs.go` 的缓存准入逻辑，不能把 `LinkCacheNone` 当成关闭缓存。
- `server/common/check.go` 的 `ShouldProxy` 会受 Web 代理和全局代理扩展名影响，`redirect` 还可能转发客户端查询参数。对该驱动的标准下载路径禁用代理与查询参数拼接，必要时增加仅该驱动启用的能力标记。验证强制代理入口不能绕过限制，其他驱动行为保持不变。

## 五、实施与验收

**阶段 1 · 验证接口。** 准备公开模型、公开数据集、私有模型、私有数据集各一个。每类分别选普通文件和 LFS 文件，记录目录响应结构、首跳状态、目标主机、有效期、跨网络匿名读取和 Range 支持。私有测试凭据仅由测试环境安全注入。若任一私有文件类型无法取得客户端可用的短效地址，记录受限范围并暂停该项交付，不以代理下载替代。

**阶段 2 · 实现只读驱动。** 完成配置、挂载、目录分页、路径映射和错误处理。以 Go `httptest` 模拟分页、截断、空目录、超时、401/403/404/429、令牌轮换及跨挂载隔离。

**阶段 3 · 验证下载并发布。** 使用禁止自动跟随的客户端断言首跳，再用无认证信息的独立客户端验证目标。执行驱动、文件系统和下载处理器回归测试，并完成以下验收。

| 验收项 | 通过条件 |
| --- | --- |
| 四种挂载组合 | 公开仓库无需令牌，私有仓库有效令牌可读，缺失、无效或撤销时无法读取受保护内容 |
| 目录正确性 | 嵌套路径、特殊字符、指定版本和子目录正确，分页无重复遗漏，截断有提示 |
| 下载正确性 | 普通文件与 LFS 文件首跳均为 302，跟随后内容与源文件摘要一致，不能返回登录页或 LFS 指针 |
| 大文件与续传 | 客户端直接向目标请求字节范围，检查 206、Content-Range 和实际字节，OpenList 不传输文件正文 |
| 权限与保密 | 未授权访问者拿不到地址，恶意跳转被拒绝，响应和日志无长期凭据，过期链接可重新获取 |
| 兼容性 | 代理扩展名、查询参数转发及并发下载均有回归覆盖，未配置 ModelScope 的实例行为不变 |

发布时附挂载示例、权限说明及已验证的文件类型。回滚时禁用对应挂载并清理缓存，不修改上游仓库。

阶段 2 · PASS（公开仓库）。Go 驱动实测上述两个仓库自动解析分支，并验证 BAAI/bge-m3 的 master 分支 /1_Pooling 子目录。空数组表示空目录，实测不存在的模型目录返回 Files=null，按错误处理。

阶段 3 · PASS（公开仓库）。通过本机 HTTP 服务、实际签名中间件和下载处理器并发请求上述挂载示例中的两个 README.md、colbert_linear.pt 和 train.csv。四个首跳均为 302，独立匿名客户端读到的字节数和 SHA-256 均匹配，两个 LFS 文件均正确返回 206 和 16 字节。启用签名后无签名请求返回 401 且无 Location，强制代理返回 403。验证方式为设置 MODELSCOPE_LIVE=1 后运行驱动和处理器的公开仓库测试。管理页视觉检查和跨网络验证为 MANUAL/PENDING。
