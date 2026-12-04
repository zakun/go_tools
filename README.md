# go_tools

日常工作用的 Go 命令行工具集，基于 Cobra 构建，目前主要承载「职导狮导题」相关的两条业务链路：

- `imp-question`：按科目把 Excel 题库批量导入 MySQL，支持覆盖式重导、分批写入、防误写的 `--dry-run`。
- `x-question`：对 `x_question` 临时表做批量清洗——规范化题干（`title`）或按源题回填答案（`answer`）。

数据源和目标都是 MySQL，没有 Web 服务、没有常驻进程，属于「跑完即退出」的批处理工具。

## 技术栈与运行环境

| 项目 | 说明 |
|---|---|
| 语言 | Go 1.22+（`go.mod` 声明 1.22.2，本机已验证 go1.26.2 windows/amd64） |
| CLI 框架 | `github.com/spf13/cobra` v1.8.1 |
| ORM | `gorm.io/gorm` v1.25.12 + `gorm.io/driver/mysql` v1.5.7 |
| Excel 解析 | `github.com/xuri/excelize/v2` v2.8.1 |
| 配置 | `gopkg.in/ini.v1`，读取 `my.ini` |
| 数据库 | MySQL 5.7 / 8.0，字符集 `utf8mb4` |
| 操作系统 | 跨平台；本地开发主要在 Windows（PowerShell）/ macOS / Linux 均可 |

## 架构说明

### 分层结构

```
main.go                    入口，仅调用 cmd.Execute()
cmd/                       Cobra 命令层：参数解析、参数校验、组装 Options
  root.go                  根命令 tools（版本 1.0.0）
  impQuestion.go           imp-question 命令
  xquestion.go             x-question 命令
config/                    配置层：定位并加载 my.ini，提供 Get(key, section)
database/                  数据访问基础设施：按配置段名缓存 GORM 连接池
models/                    GORM 模型：Question / User / Profile
import_question/           导题业务：遍历目录 → 解析 Excel → 删旧题 → 分批写库
xlsx/                      Excel 通用读取封装：逐行回调 + 行级错误收集
xsearch/                   x_question 清洗业务：题干规范化、答案回填
logger/                    文件日志（runtime/<日期>_app.log）
common/                    控制台输出与字符串工具
runtime/                   运行时目录（Excel 源文件、日志），不入库
```

### 关键设计

- **配置与库名解耦**：`my.ini` 里每个 `[db_xxx]` 段就是一套数据库连接，命令用 `--db <段名>` 选择，代码中不出现具体库名。`config.locate()` 会从当前工作目录向上查找 4 层 `my.ini`，因此在子目录或 `go test` 中也能加载。
- **连接池按段名缓存**：`database.DbName(name)` 用 `map + sync.Mutex` 缓存每个配置段的 `*gorm.DB`，同一段只建一次连接；失败不缓存，下次调用会重试。连接池参数为 `MaxOpenConns=20`、`MaxIdleConns=10`、`ConnMaxLifetime=30m`、`ConnMaxIdleTime=5m`（生命周期不能设 0，否则被 MySQL `wait_timeout` 掐断的空闲连接会继续被使用，报 `invalid connection`）。
- **行级错误不中断**：`xlsx.Process` 只把「文件打不开 / 工作表读不到」当作文件级错误返回；单行格式问题记录到 `RowErrors` 后继续解析下一行，最后由导入流程逐文件提示并汇总。坏一行不会让整批 48 个文件白跑。
- **覆盖式导入**：以 `uid + from` 作为一批数据的身份标识。导入前删除同 `uid + from` 的旧题，因此同一批数据可反复导入覆盖；换 `--uid` 或 `--from` 即为新批次，互不影响。删除动作延后到「确实有数据要写」时才执行一次，避免解析全失败却先清空旧数据。
- **不滥用 panic**：业务错误一律向上返回；`common` 包刻意不提供「出错就 panic」的 helper。
- **dry-run 先行**：`--dry-run` 仍会解析 Excel、校验科目（只读查库），但跳过删旧题和写库，并提前报告「正式导入将删除 N 条」「预计写入 N 条」及所有问题行。

### 两条业务链路

**1. 导题链路（imp-question）**

```
my.ini 配置段
   ↓
filepath.WalkDir 遍历 --dir 下的 *.xlsx
   ↓  文件名(去 .xlsx) → subject.name 精确匹配 → 取 subject.key
xlsx.Process 从第 2 行开始逐行解析
   ↓  formatSingleQuestion：题型 / 选项 / 答案 / JSON 结构转换
FileData（题目切片 + 行级错误）
   ↓  channel 交给主循环
首次有数据时 DeleteImported(uid, from)
   ↓
BatchInsertData 按 --batch 分批 CreateInBatches 写入 question 表
   ↓
输出：每文件解析/写入条数、跳过行、失败文件、总耗时
```

**2. 清洗链路（x-question）**

```
x_question 表 FindInBatches 每批 1000 条
   ├─ 不带 -t：origin_title → 去 HTML 标签 → Replace 正则规范化 → 写回 title
   └─ 带 -t  ：按 question_id 查 question 表 → 按题型还原答案文本 → 写回 answer
```

## 数据库准备

建表 SQL 见 `db_tables_sql.sql`，科目初始数据见 `subject_init.sql`（与 `runtime/xlsx` 下的 48 个文件名一一对应）。

| 表 | 用途 |
|---|---|
| `user` / `profile` | 用户与用户资料（GORM 软删除模型，当前业务链路未直接使用） |
| `subject` | 科目字典，`name` 必须与 Excel 文件名（去 `.xlsx`）完全一致，`key` 唯一 |
| `question` | 题库主表，导题写入目标 |
| `x_question` | 临时处理表，`x-question` 命令的读写对象，可随时清空重建 |

注意：`option`、`from`、`type`、`key` 等是 MySQL 保留字，手写 SQL 时必须加反引号。

初始化步骤：

```sql
CREATE DATABASE zk_test DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_general_ci;
```

然后依次执行 `db_tables_sql.sql`、`subject_init.sql`。

## 本地运行

### 1. 准备 Go 环境

```powershell
go version        # 需 1.22 及以上
```

### 2. 拉取依赖

```powershell
cd D:\code\golang\go_tools
go mod download
```

如国内网络较慢，可先设置代理：

```powershell
go env -w GOPROXY=https://goproxy.cn,direct
```

### 3. 生成本地配置

复制模板并按本机 MySQL 修改：

```powershell
Copy-Item my.example.ini my.ini
```

`my.ini` 示例结构：

```ini
app_mod = develment

[paths]
runtime = ./runtime

[db_local]
Port = 3306
Host = "127.0.0.1"
Username = "root"
Password = "your_password"
Database = "zk_test"
```

- 段名可任意，如 `db_local`、`db_test`、`db_prod`，命令用 `--db` 指定。
- `my.ini` 已在 `.gitignore` 中忽略，不要把真实账号密码提交到仓库。
- 如需连接多个库，追加多个 `[db_xxx]` 段即可。

### 4. 准备 Excel 与运行时目录

- 题目 Excel 放到 `--dir` 指定目录，默认 `./runtime/xlsx`。
- 每个 `.xlsx` 的文件名（去扩展名）必须是 `subject` 表中已存在的科目名，否则该文件会被提示「科目不存在」并跳过。
- `runtime/` 同时是日志目录，日志按天写到 `runtime/YYYY_MM_DD_app.log`。目录必须存在，否则日志文件会打开失败（当前实现会静默忽略）。

### 5. 先跑 dry-run 校验

```powershell
go run . imp-question --db db_local --dir ./runtime/xlsx --dry-run
```

确认输出的「解析条数 / 预计写入条数 / 跳过行 / 失败文件」符合预期，且待删除旧题数量正确，再正式导入。

### 6. 正式导入

```powershell
go run . imp-question --db db_local --dir ./runtime/xlsx --uid 36 --from zk-20240902-imp --batch 100
```

## 命令参考

### imp-question（职导狮导题）

```text
tools imp-question [flags]

--db string      数据库配置段名（my.ini 中的 section），默认 db_local
--dir string     Excel 目录，每个 .xlsx 文件名即科目名，默认 ./runtime/xlsx
--uid int        写入 question.uid，同时作为旧题识别条件，默认 36
--from string    写入 question.from，同时作为旧题识别条件，默认 zk-20240902-imp
--batch int      分批写入条数，默认 100
--dry-run        只解析校验并报告，不删旧题、不写库
--workers int    并行解析的文件数，0 表示自动（min(CPU 核数, 8)，上限 16）
--subject strings 只导入指定科目（按 .xlsx 文件名），可逗号分隔或重复传入
```

要点：

- `--from` 不能为空（否则可能误删其它来源的数据），命令会直接报错。
- `--subject` 会先校验「文件存在 + 科目存在」，一个都没匹配到时**不做任何改动**直接报错退出；
  此时删旧题也只删这些科目（`subject_key IN (...)`），不会把同批其它科目的旧题一起清掉。
- 删除与插入不在同一事务内；单进程重复导入是幂等的，但不要并发跑两个导入进程。
- 单个文件解析失败（科目不存在、打不开、内容损坏等）一律记录后继续处理剩余文件，
  全部跑完后汇总「解析失败文件：N」并以非 0 退出，同时打印首个错误。
- 解析是并行的（`--workers`），写库仍串行：每个文件解析完就交给主协程分批插入，不会并发写同一张表。

### x-question（x_question 清洗）

```text
tools x-question [flags]

--db string   数据库配置段名，默认 db_local
-t, --answer  回填答案模式；不带该参数则清洗题干 title
```

- 清洗题干：读取 `origin_title`，经 `TrimHtmlTags` + `Replace`（去题号、统一中英文标点、压缩空白等）后写回 `title`。
- 回填答案：按 `question_id` 查 `question` 表，按题型还原为可读答案文本：
  - 单选 / 多选：把答案键（A/B/C…）映射为选项内容，逗号拼接；
  - 判断：`result = 1` 为「正确」，否则「错误」；
  - 填空：选项文本换行转逗号；
  - 其它：取 `analysis`。
- 回填时若 `question_id` 在 `question` 表里查不到：**不修改该行 `answer`**，只逐条记录日志
  （`x_question.id`、`question_id`、`title`），整批继续，末尾汇总「未找到答案: N」；
  只有真正的数据库错误才会中止。

### 通用

```powershell
go run . --help
go run . --version
go run . imp-question --help
```

全局参数（所有子命令通用）：

```text
--log-dir string   日志目录，按天生成 YYYY_MM_DD_app.log，默认 runtime
```

日志同时写屏幕和当天文件；目录不存在会自动创建，创建失败则命令直接报错退出（不再静默丢日志）。

## Excel 模板格式

读取首个工作表，**从第 2 行开始**（第 1 行为表头，自动跳过）。每行至少 15 列，列含义如下：

| 列下标 | 表头 | 用途 |
|---|---|---|
| 0 | 题干 | 写入 `question.question` 与 `content` |
| 1 | 题型 | 必须是 `单选题` / `多选题` / `判断题`，其它值该行判为格式错误 |
| 2 | 题型名称 | 当前未使用 |
| 3–13 | A项内容 … K项内容 | 最多 11 个选项，按非空顺序重新编号为 A、B、C… |
| 14 | 答案 | 单选/多选：逗号分隔的字母，如 `A,C`；判断题：`正确` / `错误` |
| 15+ | 解析、材料ID、分值、章节… | 当前未导入 |

题型映射关系：

| Excel 题型 | `question.type` | `question.q_type` |
|---|---|---|
| 单选题 | 1 | 33 |
| 多选题 | 2 | 34 |
| 判断题 | 3 | 28 |

答案落库格式：

- 单选/多选：`answer` 存 JSON 数组（如 `["A","C"]`），`result` 存序号（如 `1,3`）；
- 判断题：`answer` 存 `["t"]` 或 `["f"]`，`result` 存 `1` 或 `0`；
- 选项：`options` 存 `[{"k":"A","c":"..."}]` 形式 JSON，`option` 存纯文本拼接。

## 构建与分发

```powershell
# 当前平台
go build -o tools.exe .

# 交叉编译 Linux amd64
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o tools .
```

运行编译产物时，工作目录需能看到 `my.ini` 和 `runtime/`：

```powershell
.\tools.exe imp-question --db db_local --dir .\runtime\xlsx --dry-run
```

## 测试

```powershell
go test ./...
```

现有覆盖：

- `database/database_test.go`：同段连接只建一次、不同段各自缓存、建连失败不缓存；
- `xlsx/basic_test.go`：坏行记录后继续解析、文件不存在返回文件级错误；
- `import_question/importTemplate_test.go`：题型映射（单选/多选/判断）、选项拼接、答案与 Result 转换、空选项跳号、坏行拒绝；
- `import_question/processFile_test.go`：`--workers` 规整（0/负数自动、超上限压到 16）、`--subject` 规整（逗号分隔、去空白、去重）；
- `xsearch/question_test.go`：`TrimHtmlTags` 与 `Replace` 的表驱动用例；
- `logger/log_test.go`：目录自动创建、屏幕与文件双写、重复 Init 关旧句柄、并发写不串行、Close 幂等、目录不可建时报错；
- `models/question_test.go` / `models/question_sql_test.go`：表名、17 列与建表语句一一对应、特殊列映射、自增主键类型，以及零网络 DryRun 校验 INSERT 列。

## 已知限制

- 导题的列位置、题型映射、`q_type` 取值硬编码在 `import_question/importTemplate.go`，改 Excel 模板需要改代码。这是有意保留的：导入模板是固定格式，不做配置化，模板若改版只改 `formatSingleQuestion`。
- 导入的解析阶段已并行（`--workers`，默认 `min(CPU 核数, 8)`，上限 16）；写库仍串行。
  实测 48 个文件 1.1 万条：dry-run 解析由 2.2s 降到 1.15s；真实写库时瓶颈在 MySQL，
  `--batch 100` 约 12s，`--batch 500` / `1000` 约 4.2～4.5s（批量越大往返越少，但单次事务占用内存也越高）。
- `question` 表同时存在 `analysis` 与 `analyze` 两个历史冗余字段，已确认按历史约定保留，不做字段精简；`models.Question` 的 17 个字段与表列一一对应，约束由 `models/question_test.go` 锁定。
- 更细的优化项与进度见 `todo-list.md`。

## 目录速览

```
.
├── main.go
├── cmd/                 命令定义
├── config/              my.ini 加载
├── database/            GORM 连接池
├── models/              数据模型
├── import_question/     导题业务
├── xlsx/                Excel 读取封装
├── xsearch/             题干/答案清洗
├── logger/              统一日志（屏幕 + 当天文件）
├── common/              通用工具（UniqueString 等）
├── runtime/             日志与 Excel（git 忽略）
├── db_tables_sql.sql    建表语句
├── subject_init.sql     科目初始数据
├── my.example.ini       配置模板
└── todo-list.md         优化清单
```
