# CLI 与 Go SDK 搜索变更

## 搜索结果

- 移除了单行 10 MiB 的静默截断。CLI 和 SDK 都能匹配长行末尾，并返回完整行和匹配位置。每个 worker 需要容纳正在读取的整行。
- 多个 `-g` 或 `Options.Globs` 按最后一条匹配规则决定是否包含当前条目。显式包含可覆盖该条目的 ignore 规则。
- `-w` 和 `Options.WordRegexp` 支持中文整词、独立标点以及带捕获组的替换。例如，搜索 `中文` 可以匹配单独的 `中文`，并跳过 `中文字`。
- CLI 显式传入 `-m0` 会跳过搜索并返回退出码 1。SDK 保留 `MaxCount: 0` 表示不限的约定。
- `-q` 搜索 stdin 时保持标准输出为空。搜索普通文件时，worker 在首个命中行停止，CLI 收到命中结果后取消其余搜索。`-c` 只累计命中行数。
- `--json` 搜索 stdin 时也会输出 `summary`。汇总中的 `searches` 和 `bytes_searched` 包含零命中文件，`searches_with_match` 只计入命中的文件。

## SDK 用法与并发

`Search` 和 `SearchWithErrors` 默认按文件返回匹配详情。可根据调用方需要组合以下选项。

| 用途 | 选项 | 如何读取结果 |
| --- | --- | --- |
| 只统计命中行 | `CountOnly: true` | 读取 `res.Stats.Matches`。同一行命中多次只算一行，此模式不收集行文本、子匹配或出现次数。 |
| 包含零命中文件 | `IncludeUnmatched: true` | 每个成功搜索的文件也会返回统计，可与 `CountOnly` 组合使用。 |
| 判断是否存在匹配 | `CountOnly: true, MaxCount: 1` | 每个文件最多计一行，在首个命中结果到达时调用 `cancel()`。 |

SDK 在目录遍历和 worker 完成后关闭内部错误通道，避免取消期间遍历协程与通道关闭发生竞态。启用排序时，尚未按序发出的任务数限制为 worker 数的两倍。排序仍需先收集路径，完整结果模式仍需容纳单个文件的匹配详情。

## 本机验证

使用 Go 1.27.0 在 Linux 上验证。`make test`（含 `-race`）、`go vet -mod=vendor ./...` 和 `git diff --check` 通过。覆盖目录遍历和排序输出期间取消的回归测试连续运行 30 次通过。

| CLI 场景 | 修复前 | 修复后 |
| --- | ---: | ---: |
| `-Fi ab` 搜索单行 256 KiB 的小写 `a`，耗时 | 1.07 秒 | 5.2 毫秒 |
| `-c` 搜索 20 万行全部命中的文件，峰值内存 | 约 82 MiB | 约 13 MiB |
| `-q` 搜索相同文件，峰值内存 | 约 68 MiB | 约 13 MiB |

SDK 基准在同一版代码上比较两种返回模式。样例包含 50 个文件、5,000 个命中行。三次运行的中位数如下，分配量为每次搜索累计分配的字节数。

| SDK 模式 | 每次搜索耗时 | 每次搜索分配量 |
| --- | ---: | ---: |
| 完整匹配详情 | 5.72 ms | 2.65 MB |
| `CountOnly` | 5.15 ms | 0.35 MB |

可在仓库根目录运行 `go test -mod=vendor -run '^$' -bench '^BenchmarkSearch$' -benchmem -count=3 .` 复测 SDK。接口细节见 [SDK 参考](../docs/sdk-reference.md) 和 [CLI 参考](../docs/cli-reference.md)。
