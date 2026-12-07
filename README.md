# template

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。
- 各语言的实现都要通过的用例：`tests/cases/<操作>.json`，一个操作一个文件（`operation`、`cases`）。每个用例是一批里的一项：`params` 是整批共用的参数，`gear_test.go` 的 `batch` 写明哪几个字段组成请求里的一项，`note` 说明这个用例测什么，其余字段是这一项的结果；`batch` 的字段为空时，用例的 `request` 是整个请求，其余字段是整个响应。
- 用例由 `tests/make/`（Go 的 `main` 包，只用标准库）生成：改了生成器后在仓库根上 `go run ./tests/make tests` 再提交，`TestGeneratedCasesAreCurrent` 重新生成并逐字节比。Office 模板在 `tests/make/opc.go` 里一个部件一个部件写出来，期望的结果照写进去的模板与数据手写在生成器里，不来自任何填充程序，这些用例的 `source` 是 `reference`；`render-text.json` 先放 Mustache 规范 v1.4.3 的 interpolation、sections、inverted、comments、partials、delimiters 六个文件里数据是对象的全部用例（规范的文件连同 MIT 许可证存在 `tests/sources/mustache-spec/`，取自 [mustache/spec](https://github.com/mustache/spec) 的 v1.4.3 标签，期望照抄规范，`source` 是那个文件的网址），再放这个 Gear 自己的（`reference`）。结果里没有实现回显的字段，用例文件不写 `echo`。
- 差分核对（launchpad `docs/platform/gears.md` 2.4 节）：参照实现要另一种运行时，只存它们在用例上的输出，`TestReferenceOutputs` 逐条读回比较（填出的文件经 `internal/describe` 读成用例的样子；参照只表达得了“出文件或失败”，不比问题代码），每条 `skip`（表达不了）与 `differs`（已知不同）写明为什么，缺的、重复的、没理由的与其实一致的 `differs` 都报错：
  - `tests/sources/docxtemplater-fill-docx.json`：docxtemplater 3.71.1（Node.js 24.21.0、pizzip 3.3.0）填 `fill-docx.json` 的每个用例，设置写在文件的 `reference` 里，用提交 e303ba0 的 `bench/native/docxtemplater.mjs` 的同一套设置导出。
  - `tests/sources/docxtemplater-fill-pptx.json`：同上，填 `fill-pptx.json`。
  - `tests/sources/xlsx-template-fill-xlsx.json`：xlsx-template 1.4.7（Node.js 24.21.0）填 `fill-xlsx.json`，模板先照提交 e303ba0 的 `bench/native/xlsx_template.mjs` 改写成它的语法；七个用例它都表达不了（跨行的行节，或没有共享字符串部件的工作簿），只记理由。
- 填出的文件按内容比，不按字节：用例里每个文件写成 `internal/describe` 读出的样子（docx 的正文段落与各故事、图形 ID、域；xlsx 的单元格类型与值、合并、超链接、条件格式、验证、定义名、表；pptx 每个形状的文本、表格、图片与 ID、备注；都带排好序的部件名），测试与对比程序读回输出再比。
- 安全输入都在用例里：DTD 与外部实体、压缩炸弹、不是 ZIP、给错了格式的包（工作簿交给 fillDocx）、数据里的标记与公式（原样成为文字）、控制字符、不是图片的图片、自己包含自己的局部模板、超过迭代、深度与输出限额的模板与数据；时间限额与模板大小的限额在 `gear_test.go` 里用配置测。
- Go：`github.com/ZhijieGears/template`；`template.New(数据目录, 配置)` 实现生成的 `gen.Handler`，launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。操作的错误响应引用契约里的 `#/components/responses/Problem`，`Gear.NewError` 用 `gearkit.ProblemFor` 填它。
- 单独运行：`gear-template serve --socket PATH` 或 `--port N`，配置用 `--config FILE`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 没有加载单位：每个操作只用请求里的模板与数据，不从代码或数据建任何东西。

## 操作

| 操作 | 路径 | 做什么 |
| --- | --- | --- |
| `fillDocx` | `/docx/fill` | 填 Word 模板：占位、跨段落与表格行的节、相等节、图片；正文、页眉页脚、脚注尾注、批注都填 |
| `fillXlsx` | `/xlsx/fill` | 填 Excel 模板：行节按数据重复，单值的单元格按类型写，公式、合并、条件格式、验证、定义名、表与图表的引用跟着行走；整行流式写出 |
| `fillPptx` | `/pptx/fill` | 填 PowerPoint 模板：幻灯片与备注的文本框、表格，节重复段落、表格行与形状，图片换掉整个形状 |
| `renderText` | `/text/render` | 渲染纯文本模板：Mustache 规范 v1.4.3（不含 lambda）加相等节，带局部模板，HTML 转义可关 |

每个操作一个请求带一份模板与 1 到 1000 份数据，每份数据各出一个结果（这就是“一份模板、多份数据的批量生成”）。模板语言、各种位置上的节重复什么、问题怎样报写在契约的 `info.description` 与各个操作里。

沙箱：模板只能读给它的数据，不能调用函数、读文件或联网；条件只写字段名（`{{#字段}}`、`{{#字段=值}}`），要判断的事在数据里先算好。限额防不可信的模板与数据，都由 gear.yaml 的 `config` 的 `limits` 配置（默认值与范围在那里）：

| 限额 | 管什么 |
| --- | --- |
| `file_bytes`、`unpacked_bytes`、`parts`、`ratio` | 打开模板包：文件大小、解压后的总大小、ZIP 条目数、单个部件的压缩比 |
| `template_bytes` | 文本模板连同局部模板的字节数 |
| `iterations` | 一次渲染（一份数据）里节的重复与局部模板的展开次数 |
| `depth` | 一次渲染里节与局部模板的嵌套深度（局部模板的递归也算） |
| `output_bytes` | 一次渲染写出的字节（文本，或压缩前的各部件）；xlsx 超过 1048576 行也算 |
| `time_ms` | 一次渲染的时间；请求的 `Gear-Timeout` 管整个请求 |

超过限额的那份数据的结果带上问题、不出文件，别的数据照常。

功能目录分给这个 Gear 的功能：

- docx 模板填充：占位、循环表格、条件段落、图片
- xlsx 模板填充：公式、样式、条件格式、大数据流式写
- pptx 模板填充
- 一份模板、多份数据的批量生成
- 模板语言沙箱渲染

每个功能做到了哪一步、依据哪些标准、五类候选找到了什么、比过哪些、选了哪个：[`candidates.yaml`](candidates.yaml)（写法见 devkit 的 README）。

## 候选与选择

六个部分都选了自己写的（`rewrite` 都是 `flawed`）：自己的实现用例全过，测过的候选都缺核心功能或没有限额，在它们过的那些用例上文档与表格的填充自己写的快 1.4–17 倍，只有文本渲染比 cbroglie/mustache 每次慢约 0.5 µs。候选的盲核对已做，补进的 bobiverse/docxplate（2/35）与 go-mustache/mustache（136/149）都没通过适配。计时只为在几个都通过适配的实现里选一个：六个部分里只有“xlsx 大数据流式写”有两个（自己写的与 excelize）：自己写的耗时少约 30%、CPU 少约 25%、分配少约 17%，常驻内存不到它的八分之一，两轮相差不到 3%，差别远在波动之外（2026-12-07 在 20ca3ae 上量，别的程序约用 1.9 个核，两者都比前一次的读数慢约 12%，比值不变）；Go 或 excelize 有新版本时重新计时。其余五个部分只有自己写的通过适配，不计时（“适配已定，不测”）。没通过适配的候选都不计时：Go 的（bobiverse/docxplate、cbroglie/mustache、go-mustache/mustache）只跑正确性测试，Node.js 的对比程序已去掉；`candidates.yaml` 里它们与这五个部分已有的读数是这条规则之前量的，留作记录，原始输出在 `bench/results/`，量它们的程序（`bench/native/`、`bench/subset`、各自的 `bench/footprint/` 程序）在提交 e303ba0 里。找到的现成实现大多不能原样跑这里的用例：模板语言是带表达式的 Jinja2、Liquid、Go text/template、C# 或 JEXL，与“条件只写字段名”冲突；或者只做占位替换、只能从空白写、停止维护、要另起 JVM 或 .NET 服务。语义最接近的几个按原生方式比：docxtemplater（docx、pptx、批量）、easy-template-x（docx）、xlsx-template（xlsx 两个部分）。Go 的进程内比：docx 填充与 bobiverse/docxplate，文本渲染与 cbroglie/mustache（它没有任何限额，自己包含自己的局部模板会让进程崩溃）、go-mustache/mustache，xlsx 大数据流式写与 excelize 的 StreamWriter。LibreOffice 26.2.6 打开用例填出的全部 29 个文件都转成了 PDF（`bench/results/2026-12-05-libreoffice/`，`bench/dump` 写出这些文件）。读数、每个候选没选的理由与五类找到的候选见 `candidates.yaml`。

自己写的实现跟随的上游：Office 的三种格式照 ECMA-376 第 5 版（ISO/IEC 29500:2016）与 Open Packaging Conventions，模板语言照 Mustache 规范 v1.4.3（存在 `tests/sources/mustache-spec/`）。每半年对照一次：ECMA-376 有新版、Mustache 规范打了新标签时，读变更、补用例，规范的用例换成新标签的文件后重新生成；差分参照 cbroglie/mustache、excelize 有新版本时重跑 `bench/compare` 的正确性测试，看通过数有没有变；docxtemplater 有新版本时用提交 e303ba0 的 `bench/native/` 重跑它的通过数。

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`。`bench/compare/parts.go` 列出每个部分的用例与 Go 的对比程序跑的候选（没通过适配的不写 `Footprint`，只跑正确性测试、不计时）；“xlsx 大数据流式写”（20000 行）与“批量生成”（三个用例文件里每个出文件的用例各配 100 份数据为一个请求）的用例由 `bench/large` 生成；每个部分的结果都读回成 `internal/describe` 的样子再比。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
