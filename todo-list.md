# go_tools 待处理优化清单

> 来源：2026-11-30 架构梳理；2026-12-01 二次复核（仓库清理、`--db/--dir` 已完成）。
> 状态：`[x]` 已完成 / `[~]` 部分完成 / `[-]` 决定不做 / `[ ]` 待处理。

## 进度概览

| 状态 | 数量 | 条目 |
|---|---|---|
| `[x]` 已完成 | 18 | 1、2、3、4、5、7、8、9、10、11、12、13、14、15、16、17、18、19 |
| `[~]` 部分完成 | 0 | — |
| `[-]` 决定不做 | 1 | 6 |
| `[ ]` 待处理 | 0 | — |

---

## 需要优先处理的（按上手顺序）

### 第一优先（已清空）

`imp-question` 端到端可用：按 `uid` + `from` 覆盖旧题后分批写入，实测 11079 条幂等（第 3、4 项）；
坏行只跳过不中断、`x_question` 不存在会明确报错（第 5 项）。
导入链路的第一优先改造已全部完成，后续按「第二优先」推进。

**配套**：第 14 项的三件套都已完成——`--dry-run`（解析校验照旧，科目查询仍读库，跳过删旧题与写库，
先报告「正式导入将删除 N 条」和「预计写入 N 条」）、`--batch`（随第 3 项落地）、`--subject`（按 `.xlsx` 文件名挑科目，删旧题范围同步收窄）。

### 第二优先：写得对、查得到问题

| 顺序 | 项 | 说明 |
|---|---|---|
| 5 | ~~10. 模型定义不完整~~ | 已完成：补 `TableName()`、17 字段显式列映射、自增主键；`analysis`/`analyze` 确认保留 |
| 6 | ~~9. FindAnswer 与事务连接不一致~~ | 已完成：`FindAnswer(tx, q)` 与写回共用同一会话，并返回查询错误 |

### 第三优先：可维护性，随时可做

已清空（原 13、11、17、15 均已完成）。

---

## 已完成（仅记录，不再处理）

| 项 | 位置 | 说明 |
|---|---|---|
| 数据库单例失效 | `database/database.go` | `db, err :=` 变量遮蔽导致每次新建连接池；改为按配置段 map 缓存 + 互斥锁，补 `Close()`、连接池参数，新增三个单测 |
| xsearch 启动即连库 | `xsearch/question.go` | 包级 `init()` 连库改为调用时取连接，仅 import 不再触发远程连接 |
| 配置路径写死 | `config/config.go` | `my.ini` 从当前目录向上查找 4 层，便于在子目录 / `go test` 下运行 |
| 业务命令空跑 | `cmd/*` | `imp-question`、`x-question` 调用体已恢复（`46a062d`） |
| 仓库清洁 | `.gitignore`、`.gitattributes` | `runtime/`（57 文件）、`*.exe`（2 个）、`my.ini` 全部移出版本库并推送；新增 `.gitattributes` 统一 LF；`68e6fbb` `fb77575` `288dc4a` |
| 生产库密码 | `my.ini` | 删除 `db_default`/`db_kaopei` 废弃配置，改为提交 `my.example.ini` 模板；`--db` 默认值切到 `db_local` |
| `getDB` 与 `sync.Once` 冲突 | `xsearch/question.go` | 去掉本包缓存，委托 `database.DbName`（已按库名缓存）；`FindAnswer` 改为接收 `dbName` |
| 命令层硬编码库名 | `cmd/*`、`import_question/*` | 两个命令增加 `--db` 并校验配置段；库名贯通 `CMD_ZDS_QSP → QuestionFile → GetSubjectKey / BatchInsertData` |

---

## 详细条目

### [x] 1. 生产库密码明文入库
- 已完成（`288dc4a`）：删除废弃的 `db_default` / `db_kaopei` 配置段；`my.ini` 移出版本库并由 `.gitignore` 忽略；提交 `my.example.ini` 模板。
- 历史遗留（可接受）：旧提交中仍有明文密码，云端账号已废弃；如需彻底清除再走 `git filter-repo`。

### [x] 2. 两个业务命令是空跑
- 已完成（`46a062d`）。

### [x] 3. 导入流程不落库
- 已完成：`Run()` 中调用 `BatchInsertData`，并按 `--batch`（默认 100）分批写入。
- `BatchInsertData` 改为返回 `(写入条数, error)`，`CreateInBatches` 的错误不再被吞掉。
- 实测：48 个文件、解析 11079 条、写入 11079 条、耗时约 11~13 秒（本机 MySQL）。

### [x] 4. 「导入前删除旧题」未实现
- 已完成：按 **`uid` + `from`** 删除，而不是按科目+题干逐题比对（后者需逐条比较，导入耗时不可接受）。
- 语义：`uid` 与 `from` 一致即视为「上一次同批导入的数据」，所以同一批数据可以反复导入覆盖；
  换一个 `--uid` 或 `--from` 就是新的一批，互不影响（实测 `uid=99/from=test-batch` 与 `uid=36` 并存）。
- 实现：`DeleteImported(dbName, uid, source)`，`from` 为空时直接拒绝（防止误删全表）。
- **时序**：删除动作延后到「确实有数据要写」的那一刻执行一次，避免解析全失败却先把旧数据清了。
- 已知限制：删除与插入不在同一事务内，**并发跑两个导入进程**仍可能插入重复数据；单进程内已验证幂等。

### [x] 5. 用 panic 做错误控制流
- 已完成：`common.CheckError` 直接删除，源码里留下一段说明，防止后续再引入「出错就 panic」的写法。
- `xlsx.Process` 改为 `error` 返回，且只表示文件级失败（打不开、取不到工作表、遍历中断）；
  单行问题记录到 `Xlsx.RowErrors`（`RowError{RowNo, Err}`）后继续读下一行；空行（Excel 末尾常见）静默跳过。
- `excelProcess` 改为返回 `error`；`HandleFile` 把 `RowErrors` 放进 `FileData.Skipped`，并补上原先被吞掉的 `GetSubjectKey` 错误。
- `processFile.go`：逐文件打印「跳过 N 行 + 原因」，末尾汇总增加「跳过行：N」和最多 3 条跳过示例。
- `xsearch.Process` 改为返回 `error`，检查 `FindInBatches` 与每条 `Update` 的错误；`affacted rows` 改为累计真实更新行数。
- 新增 `xlsx/basic_test.go`（2 个用例：坏行被记录且后续行照常解析、文件打不开返回错误）。
- 实测：构造一行「题型=未知题型」的 Excel 导入，输出 `解析：340, 写入：340, 跳过行：1`，不再 panic；
  把 `x_question` 改名后 `x-question` 返回 `Table 'zk_test.x_question' doesn't exist`，不再被当成「0 行」。

### [-] 6. 业务规则硬编码（决定不做）
- **结论（2026-12-04）**：导入模板是固定格式，业务上不会换模板，列位置与题型映射继续留在代码里，不做配置化/`rules` 包抽取。
- **已完成部分**：`Uid`、`ComeFrom` 改为命令行参数 `--uid`（默认 36）、`--from`（默认 `zk-20240902-imp`），
  贯通 `Options → QuestionFile → formatSingleQuestion`；`--from` 为空时命令直接报错。
- **保持硬编码**：`QType` 33/34/28、列位置 `r[0]`/`r[1]`/`r[3:14]`/`r[14]`、`len(r) < 15` 校验。
  若将来模板改版（列顺序、题型映射变化），改动点是 `formatSingleQuestion` 一处。

### [x] 7. 日志实现有缺陷
- 已完成：`logger/log.go` 重写为单一日志入口 `logger.Info` / `logger.Error`。
- 一条输出路径：`io.MultiWriter(os.Stdout, file)`，每行同时进屏幕与当天 `YYYY_MM_DD_app.log`，不再有 `SetOutput` 全局切换。
- 目录缺失不再静默：`Init` 里 `os.MkdirAll`，失败返回错误；`cmd/root.go` 用 `PersistentPreRunE` 统一初始化，失败即命令退出。
- 句柄管理：`Init` 重复调用会关闭旧文件（换目录/跨天不泄漏 fd）；新增 `Close()` 幂等，`Execute()` 退出前调用确保落盘。
- 并发安全：初始化与写入共用一把互斥锁，20 goroutine × 25 行并发写实测 500 行完整无串行。
- 删掉重复入口：`common.Info/Error` 已删除（原文件保留说明），全部调用点改走 `logger`；`xsearch/question.go` 里失效的 `common.Info` 调试注释一并清理。
- 新增 `--log-dir` 全局参数（默认 `runtime`），README 已补说明。
- 新增 `logger/log_test.go` 6 个用例：目录自动创建 + 双写、重复 Init 关旧句柄、并发写不串行、Close 幂等、目录不可建报错。
- 未做：`-race` 本机缺 gcc 无法运行（`cgo: C compiler "gcc" not found`），并发安全目前靠单测的行完整性断言保障。

### [x] 8. 配置读取签名不安全
- 已完成：`config.Get(key string, section ...string)`，去掉 `section[0].(string)` 的运行期类型断言 panic。
- 新增 `config.GetString(key, section ...string) (string, error)`：section 不存在、key 不存在、值为空都返回明确错误；
  `database.connection` 的 5 个配置项改走它，缺配置时得到「读取数据库配置(db_x)失败: my.ini 缺少配置项」而不是驱动层的空串报错。
- 新增 `config/config_test.go` 7 个用例：正常读取、缺失 key/section 返回空串（Get 不 panic）、缺段/缺 key/空值/多段均报错、DEFAULT 段读取。

### [x] 9. FindAnswer 与事务连接不一致
- 已完成：`FindAnswer(tx *gorm.DB, q Question) (string, error)`，读 `question` 与写回 `x_question` 现在共用 `Process` 的 `tx`，
  不再通过 `getDB(dbName)` 另取一条连接，避免「读旧答案、写新数据」的混杂。
- 同时修掉原先被忽略的查询错误：`answerText` 抽成纯函数，题型→答案文本的转换可单测；
  **查不到答案不再中断整批**——`ErrQuestionNotFound` 单独识别，该条 **不更新 `answer`**（保留原值），
  只逐条记录 `x_question.id / question_id / title`，末尾汇总「未找到答案: N」，只有真正的数据库错误才中断。
- **事务时长评估**：`database` 里配置了 `SkipDefaultTransaction: true`（GORM 不为写操作自动开事务），
  所以这里没有把整批 1000 条包进一个大事务——写入仍是逐条自动提交，不持有长事务和行锁；
  换来的是一致连接与错误可见。若以后要求严格快照（并发改 `question` 时读到的答案必须完全来自同一时刻），
  再把 batch 包进显式事务并调小 batch size 即可。
- 验证：`x-question -t --db db_local` 实跑 100 条，`affacted rows: 100`，无错误；新增 `TestAnswerText` 9 个用例
  （单选/多选/判断 result=1、0、空/填空换行/其它题型取 analysis/答案键不存在/选项 JSON 损坏）；
  另用一次性用例构造「question_id 查不到」验证：整批 100 条照常跑完、该行 `answer` 保持原值未动、日志打出
  `未找到答案，保留原 answer: x_question.id=55737, question_id=166815, title="..."`、汇总 `未找到答案: 1`（验证后已删除该临时用例并还原数据）。

### [x] 10. 模型定义不完整
- **位置**：`models/question.go`
- **已完成**：补 `TableName()`；17 个字段逐字段显式声明 `gorm:"column:xxx"`，不再依赖 GORM 默认命名策略；
  `Id` 改 `uint64` 并显式声明 `primaryKey;autoIncrement`（对应 `bigint unsigned`；原先未识别主键，INSERT 会带 `id=0`）。
- **确认保留，不做改动**：`analysis` / `analyze` 为历史冗余双列，两列都在表内，按约定永久保留；
  `addtime` 是 `bigint` 存的 Unix 秒，表内没有 `created_at`/`updated_at`/`deleted_at`，因此不嵌入 `gorm.Model`、也不改成 `time.Time`；
  `from` 保留字继续用 `ComeFrom` + `column:from`。
- **验证**：新增 `models/question_test.go`（表名、17 列一一对应、特殊列映射、主键类型、无 gorm.Model 字段）
  与 `models/question_sql_test.go`（DryRun 生成 INSERT，零网络：16 列、不含 `id`、含 `analysis`/`analyze`/`from`）；
  `go build ./...`、`go test ./...`、`go vet ./...` 全绿。

### [x] 11. 仓库内容不干净
- 已完成：`runtime/`、`*.exe`、`my.ini` 均移出版本库并推送；统一 LF。
- 生成物去向已定：`db_tables_sql.sql`、`subject_init.sql`、`x_question_insert_100.sql` 归档到 `init_sql/` 并保留在版本库，
  新环境可直接建库灌初始数据；若以后要移出，再单独议。

### [x] 12. 测试覆盖不足
- 已完成：新增 `import_question/importTemplate_test.go`（7 个用例）与 `xsearch/question_test.go`（2 个表驱动用例）。
- `formatSingleQuestion`：单选（选项换行拼接、`Answer=["A"]`、`Result="1"`、Options JSON 逐项比对）、多选（`["B","D"]` / `2,4`）、
  判断（正确→`["t"]`/1、错误→`["f"]`/0、空答案保持空）、选项中间留空时编号仍连续（A/B）、
  未知题型与列数不足均返回 `ErrInvalidQuestion`。
- `TrimHtmlTags`：普通/下标/大写标签、`<style>` 与 `<script>` 整段移除、连续空白压缩、首尾空白、纯文本。
- `Replace`：中文序号前缀、换行合并、全角标点转半角、`（1）` 与 `1.` 前缀、全角空格、下划线/破折号合并、引号转义。
- `BatchInsertData`：空数据直接返回 0 且不触库。
- 结果：`go test ./...` 全绿（database / import_question / xlsx / xsearch 四个包）。
- 未覆盖：`GetSubjectKey`（依赖真实库的 `subject` 表，未引入 mock），留待引入 sqlmock 或测试库后补。

### [x] 13. `Replace` 规则表重复维护
- 已完成：`sPattern` 切片 + `patterns` map 合并为唯一一张有序表 `replaceRules []replaceRule{pattern, replacement, *regexp.Regexp}`，
  启动时一次性编译（`buildReplaceRules`），执行时按顺序遍历，改规则只需改一处。
- 修正字符类笔误（原先 `|` 被当字面量）：
  - `^[一|二|…|十]+、*` → `^[一二三四五六七八九十]+、*`；
  - `[\s| |　]` → `[\s\x{00a0}　]`；
  - `[“|”]` → `[“”]`、`[。|．]` → `[。．]`；
  - `^[（|\(][\d|A-Z|a-z]+[）|\)]` → `^[（(][\dA-Za-z]+[）)]`；
  - `^阅读理解:[选择|…]+题` → `^阅读理解:(?:选择|…)+题`；
  - 尾部标点 `[\.\(\)|\.|\(\)\.|\?|_|-|:]+$` → `[.()?_\-:]+$`。
- 行为变化：题干里的竖线不再被误删（`甲|乙` 以前变 `甲乙`，现在保留 `甲|乙`）。
- `xsearch/question_test.go` 补 6 条回归用例：竖线保留、开头竖线、`十、` 前缀、不间断空格、阅读理解题型前缀、尾部标点剥离。

### [x] 14. 缺少命令行参数
- 已完成：`--db`（两命令）、`--dir`（`imp-question`，含存在性与目录校验）、`--uid` / `--from`（覆盖范围）、`--batch`（默认 100）、`--dry-run`、`--workers`、`--subject`。
- `--dry-run` 语义：正常解析与科目校验（只读），跳过 `DeleteImported` 与 `BatchInsertData`；
  开跑前用 `CountImported` 报告「正式导入将删除 N 条」，逐文件输出「解析 N / 预计写入 N」，
  末尾汇总「解析 / 预计写入 / 跳过行 / 解析失败文件 / 写入失败文件」。
- 实测：48 个文件、解析 11079 条、预计写入 11079 条、跳过行 0，耗时约 3 秒；连续跑三次后 `uid=99, from=dry-run-test` 的待删除数仍为 0，确认未写库。
- `--subject` 语义：按 `.xlsx` 文件名筛科目（可逗号分隔或重复传入，`normalizeSubjects` 去空白去重）。
  开跑前先校验「文件存在 + 科目存在」，**一个都没匹配到就不做任何改动直接报错**；
  删旧题与统计旧题都限定在这些科目上（`subject_key IN (...)`），只导一个科目不会清掉同批其它科目的数据。
  实测：只导「财务管理」时 `已删除旧题 341 条`、`实际处理 1 个文件，跳过其它科目文件 47 个`；
  与「跨境电子商务」同批导入后，单独重导「财务管理」再查，`跨境电子商务=419 / 财务管理=341` 两科共存（共 760 条）。

### [x] 15. 导入并发与连接池
- 已完成：`WalkDir` 生产者只做遍历派发，`--workers` 个 worker 并行解析（默认 `min(NumCPU, 8)`，上限 16），
  主协程仍串行写库；`jobs` / `results` 两个通道容量都等于 workers，
  单文件失败只记录不取消（`context` 仅用于退出时收尾），不会泄漏 goroutine 或死锁。
- 用于保护连接池：`SetMaxOpenConns(20)` 不变，workers 上限 16 留出主协程与其它查询的余量。
- 连接池参数一并收紧（`database/database.go`）：`MaxIdleConns` 5 → 10（不小于常用并发，少握手）、
  `ConnMaxLifetime` 0 → 30m、新增 `ConnMaxIdleTime` 5m——原来「永不过期」会让 MySQL `wait_timeout`
  掐断的空闲连接被继续使用，触发 `invalid connection`。
- `--workers` 的取值规整抽成 `normalizeWorkers`：`<=0` → `min(NumCPU,8)`，`>16` → 16；新增 `processFile_test.go`
  7 个用例（0/负数/1/4/16/17/64）。实测 `--workers 100` 日志打印 `workers: 16`、`--workers 0` 打印 `workers: 8`。
- 失败取消只在「删旧题失败」这一条致命路径上触发：此时已不可能写库，`cancel()` 让排队中的文件别再白解析；
  单文件解析失败不取消。
- 实测（48 个文件 / 11079 条，dry-run 走同一解析链路）：workers 1 / 2 / 4 / 8 的内部耗时 **2.22 / 1.35 / 1.28 / 1.15 秒**；
  连接池参数调整后同样条件 `--workers 8` 为 **0.95 秒**、`--workers 16` 为 **0.85 秒**（解析阶段已接近饱和）。
- 真实写库仍是瓶颈：`--batch 100` 约 12 秒，`--batch 500` 4.46 秒、`--batch 1000` 4.19 秒——
  批大小对写库的影响远大于解析并发，默认值暂不动（100），需要时可显式调大。
- 幂等复核：连续两次 `--uid 99 --from conc-test --workers 8`，第二次先删除 11079 条再写入 11079 条。
- 错误路径复核：目录里放一个「科目名存在但内容损坏」的 xlsx、一个「科目不存在」的 xlsx 与两个正常文件——
  两个坏文件都记为解析失败，其余文件照常解析（341 + 419 条），末尾 `解析失败文件：2` 并以 1 退出，
  全程不中断派发；`科目不存在` 与其它解析失败已合并为同一类（不再单独跳过）。
- 注意：日志里的序号（`N#`）仍按遍历顺序分配，但输出顺序会随解析完成快慢交错，不再严格有序。

### [x] 16. 无用变量与 demo 残留
- 已完成：`processFile.go` 的 `CQuestion` 在早前改动中已删除（清单此前未同步）。
- `cmd/toolsTest.go`（原 `zkTest.go`）重写：删掉从未生效的 `--name` / `-t`（`name`、`isTest` 两个变量）和空的 `test()` 包装，
  命令改为真正的自检 `zk-test`：校验 `--db` 配置段存在、`Host/Port/Username/Password/Database` 五项齐全，
  输出时密码脱敏为 `***`；命令标记 `Hidden: true`，不出现在 `tools --help` 的常用命令里。
- 实测：`zk-test --db db_local` 输出一行配置摘要；`--db no_such` 返回 `my.ini 中不存在配置段 "no_such"` 并以 1 退出。

### [x] 17. README 为空
- 已完成：`README.md` 已补到 300+ 行，含项目定位、命令列表（`imp-question` / `x-question`）、`my.ini` 配置与 `my.example.ini` 说明、
  Excel 模板 15 列含义、日志与全局参数（`--log-dir`）、构建分发、测试覆盖、已知限制、目录速览。
- `zk-test` 为隐藏自检命令，未列入常用命令，如需可补一行说明。

### [x] 18. `getDB(dbName)` 与 `sync.Once` 语义冲突
- 已完成：去掉本包缓存，直接委托 `database.DbName(dbName)`（内部 `map` + 互斥锁）；`FindAnswer` 改为 `FindAnswer(q Question, dbName string)`。

### [x] 19. 命令层硬编码库名
- 已完成：`--db` + `config.Conf.HasSection` 校验 + 日志留痕；库名贯通 `CMD_ZDS_QSP → QuestionFile → GetSubjectKey / BatchInsertData`；
  业务代码中不再出现库名字面量，`db_local` 只作为各命令 `--db` 的 flag 默认值存在。

---

## 一句话总结

**19 条已全部关闭**（18 项完成 + 1 项按业务决定不做：6 的业务规则硬编码，模板固定故不配置化）。
`imp-question` 现在「能写、不重复写、写得对、出错不崩、写之前能演练、解析并行、可按科目挑着导、日志统一且不丢」；`x-question` 回填答案不再跨连接读数据、缺题只记录不改数据。
