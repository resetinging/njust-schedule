# 小程序与后端架构

> 状态：现行；最后核对：2026-12-08

本文描述课表助手微信小程序与 Go/WebGo 后端的现行职责、数据流和兼容边界。

## 一、系统边界

    微信小程序
        |
        | wx.cloud.callContainer
        | JSON + X-Auth-Token
        v
    微信云托管 WebGo 服务
        |-- MySQL：用户数据、共享目录、凭据密文、订阅额度、校园服务与咨询线索
        |-- Redis：可选的跨进程登录会话
        |-- 智慧理工 SSO：密码登录、二维码登录
        |-- 强智本科教务 / 研究生教务：抓取与提交
        |-- 江苏汇文 OPAC（匿名只读）：公共纸本馆藏检索与逐册库存
        '-- 微信接口：订阅消息

核心边界：

- 小程序负责展示、交互、本地缓存、GPA 和评教评分等界面侧计算。
- 后端负责认证、会话、教务访问、HTML 解析、数据隔离、共享缓存、提醒和管理。
- 小程序不直连教务，不自行构造教务表单；图书馆公共馆藏也只经本服务转发。
- 后端解析目标页面的真实表单字段后再提交，不猜测字段名。
- 图书馆上游是公开 OPAC，匿名访问，不携带任何用户教务 Cookie/SSO 凭据；接口仍要求本服务登录态。

## 二、运行时分层

| 层 | 目录 | 职责 |
|---|---|---|
| 入口 | cmd/server | 配置、日志、信号处理和优雅停机 |
| 应用装配 | internal/app | MySQL、Schema 校验和 HTTP 服务组装 |
| HTTP | internal/httpapi | 路由、认证、响应契约、管理端和后台任务 |
| 教务网关 | internal/jwc | SSO、Cookie、页面表单解析、数据抓取与提交 |
| 公共馆藏网关 | internal/library | 匿名 OPAC 检索 JSON / 馆藏 HTML 解析、ID 与响应上限校验 |
| 导师目录网关 | internal/mentor | 教师主页目录查询、详情页解析、字段归一化和内置基线 |
| 校园服务 | internal/campus | 分类、日期、服务文案、联系方式、电话卡套餐与禁用承诺校验 |
| 认证 | internal/authn | 加密密码、24 小时信任、30 天持久 Cookie、设备恢复令牌 |
| 会话 | internal/session | X-Auth-Token、LRU、单学号单 token、Redis 恢复 |
| 数据访问 | internal/store | database/sql 查询、事务和快照替换 |
| 迁移 | internal/migrate | MySQL 命名锁、幂等 DDL、版本与 Schema 校验 |
| 安全 | internal/security | AES-256-GCM、AAD 学号绑定、签名令牌 |

internal/httpapi 不直接解析教务 HTML，internal/jwc 不直接写业务数据库。共享数据刷新由 HTTP 服务编排，store 只负责持久化。图书馆请求同样由 httpapi 编排：认证/限流/缓存/并发控制在本层，解析在 internal/library；书目列表不逐条抓库存，单本明细在用户点选后按需请求。

### 图书馆公共馆藏（2026-10-29 新增）

- `GET /api/library/search`：书名/作者/ISBN/索书号检索，服务端分页；`GET /api/library/item`：单本逐册馆藏，支持 `campus=all|nanjing|jiangyin`。
- 两个接口都要求本服务登录态（`X-Auth-Token`）；本科/研究生共用，无账号类型分支。
- 上游固定为 `http://libopac.njust.edu.cn` 的 `ajax_search_adv.php` / `ajax_item.php`；不开放用户传 URL，不读取用户 Cookie，不写任何凭据。
- 缓存复用 httpapi 进程内含上界缓存：检索 30 分钟、单本 5 分钟；失败可回退 24 小时内旧值并标记 stale；同 key 并发合并；限流 + 上游并发上限（`LIBRARY_MAX_CONCURRENT`）。
- 书目 ID 为不透明字符串，校验长度/字符后仅用于固定路径 query；HTTP 200 的业务错误（“出错啦”等）与空馆藏严格区分。
- 详细契约见 [product/library-inventory-2026-10-29.md](../product/library-inventory-2026-10-29.md)。

## 三、登录与会话

### 1. 密码登录

1. 小程序向 POST /api/login-webvpn 提交学号和智慧理工密码。
2. 后端检查同学号保存的密码是否恒定时间相等，且真实验证时间未超过 CREDENTIAL_TRUST_TTL。
3. 满足信任条件时，先用持久 Cookie 恢复智慧理工和教务会话。
4. Cookie 无效或不满足信任条件时，解析智慧理工登录页表单并执行真实 SSO。
5. 登录页缺少预期表单时禁用缓存并重试一次，同时按用户名/密码字段兼容表单 ID 变化；页面异常不消耗密码失败额度。
6. 同一学号的并发登录共享一次上游请求，避免自动重登风暴触发 429。
7. 智慧理工要求验证码时，使用本地 ONNX Runtime + ddddocr 模型识别并提交；识别失败才回退二维码登录。
8. 成功后保存 AES-GCM 密码密文、持久 Cookie，并签发新的 X-Auth-Token。
9. 新 token 会顶掉同学号旧 token，然后异步预抓必要数据。

密码密文使用学号作为 AAD，不能跨账号解密。管理员接口不返回明文密码。

### 2. 二维码登录

1. POST /api/sso-qr/start 创建临时扫码会话并返回二维码。
2. GET /api/sso-qr/status 轮询智慧理工状态。
3. 用户确认后，后端换取 SSO 票据并进入教务。
4. 后端从实际教务页面识别学号、姓名和账号类型，保存持久 Cookie 并签发 token。
5. 后端同时签发设备恢复令牌，数据库只保存加密摘要和到期时间；小程序保存原始令牌。

二维码登录不会凭空得到密码，因此只更新 Cookie，不创建密码记录。会话失效时，
小程序可凭设备恢复令牌调用 `POST /api/resume-session` 复用持久 Cookie；
恢复令牌无效或教务 Cookie 过期后才要求重新扫码。

微信订阅使用的 `X-WX-OPENID` 只在请求经过微信云托管网关时可信。生产服务必须置于该网关之后，由网关覆盖该请求头，不得把容器端口绕过网关直接暴露给公网；后端还会拒绝超长或包含非法字符的 OpenID。

### 3. 三类状态

| 状态 | 默认有效期 | 用途 |
|---|---:|---|
| X-Auth-Token 会话 | 12 小时无活动 | 小程序访问本服务 API |
| 保存密码的信任 | 24 小时 | 相同密码输入时允许优先探测 Cookie |
| 持久教务 Cookie | 30 天上限 | 减少重复 SSO 和供后台共享任务使用 |
| 设备恢复令牌 | 30 天上限 | 扫码或密码登录后恢复失效的 X-Auth-Token |

退出登录和管理员删除会话会删除第一类状态并撤销设备恢复令牌，不删除密码和持久
教务 Cookie。新登录会覆盖同学号旧恢复令牌，保持单学号单会话语义。

未配置 Redis 时 token 在单实例内存中；配置 Redis 后，会话密文写入 Redis，并使用学号到 token 的映射保证单学号单会话。Redis 写失败时不切换内存会话。

### 4. 合作商验收账号

- 合作商与学生共用 `/api/login-webvpn` 和同一个登录页。
- 后端先比较 `PARTNER_PREVIEW_USER`；命中时使用 `PARTNER_PREVIEW_PASSWORD` 做恒定时间比较，签发 `role=partner` 会话，不进入学生 SSO。
- 固定合作商主体没有 Cookie、JWC Client、教务预抓或真实学生数据；课程、考试、成绩、四六级和学业进度返回集中维护的只读虚构演示数据，并标记 `demo_mode:true`；刷新接口不写数据库、不触发教务。评教和学籍仍返回空数据。
- 合作商账号可浏览完整功能导航和共享能力；登录按 IP 限制 5 次/分钟，单账号保留一个会话。
- 合作商密码只保存在后端环境变量，不进入仓库、日志或前端；关闭 `PARTNER_PREVIEW_ENABLED` 即可撤销入口。

## 四、用户数据

每个用户的数据均以 student_id 隔离：

| 数据 | 表或存储 |
|---|---|
| 课表 | courses |
| 考试 | exams |
| 成绩 | grades |
| 四六级 | cet_scores |
| 评教 | evaluations |
| 用户设置、密文密码、持久 Cookie、校历、培养方案、学籍 | user_settings |
| 反馈 | feedback |
| 订阅额度与提醒任务 | user_settings、reminder_tasks |

刷新流程先完成教务请求和解析，再在数据库事务中替换对应快照。抓取失败不会先删除旧数据，数据库写入失败会回滚。

普通查询优先读取 MySQL。用户数据不再夜间批量预热，登录也不触发全量教务预抓：登录只建立服务端会话，页面直接读取已有快照；首次使用或缓存为空时由用户主动刷新。用户主动刷新、考试页 30 分钟静默刷新以及有提醒额度的考试/成绩生命周期检测，是个人教务数据更新的三条路径。

用户主动刷新默认访问教务：课表、考试、成绩、四六级、评教、校历、培养方案、学籍和全量刷新均实时回源。`ALLOW_LIVE_REFRESH=0` 仅供运维临时关闭实时刷新。考试刷新按用户 3 次/分钟限流。小程序通过 GET /api/sync/versions 只比较版本，再决定是否下载完整数据。

完整刷新边界见 [数据刷新策略](../product/data-refresh-policy.md)。

## 五、共享数据

### 1. Cookie 来源

空教室、教室整周课表和蹭课目录按以下顺序选择本科会话：

1. 随机活跃本科会话
2. 随机持久化本科 Cookie
3. 本科服务账号

每个候选都先探测并恢复教务会话。服务账号的 Cookie 失效时，后端可使用管理端保存的加密密码重新登录。研究生会话不会进入该池。

### 2. 空教室

- GET /api/free-classrooms 只要求小程序从服务端取结果。
- 小程序优先传 `date=YYYY-MM-DD`；后端按教学第一周换算星期和周次，旧客户端的
  `weekday`、`week` 参数继续兼容。
- 相同参数的并发请求会合并。
- 内存缓存持续到次日 00:02。
- 开启 FREE_CLASSROOM_PREWARM 时，启动和每日 00:02 预热本周一至周日、两校区各大节。
- 用户请求只读缓存；未命中时立即返回“服务端正在准备数据”，由后台补缓存，不在请求线程访问教务。
- 小程序展示江阴校区时保留后端返回的全部有效教学楼分组；孝陵卫继续聚焦Ⅰ至Ⅳ教学楼。

### 3. 教室整周课表

- `GET /api/classroom-buildings` 按校区和学期读取教务教学楼 ID/名称，缓存 24 小时。
- `GET /api/classroom-schedule` 按教学楼、教室、学期、周次和节次查询整周课表；表单使用 `xnxqh / xqid / jzwid / zc1 / zc2 / xq / xq2 / jc1 / jc2`。
- 教室课表与空教室使用同一类共享本科会话池，研究生和博士生登录后也可只读使用；不会使用研究生会话访问本科教务。
- 用户请求先读共享缓存；未命中时返回准备中并由后台补缓存，缓存持续到次日 00:02。
- 教室结果包含房间、课程、教师、周次、班级、星期和节次，小程序复用只读 `week-grid` 展示。
- 空教室页面只展示空闲教室名称，不再点击打开教室排课；独立“教室课表”和“教师课表”入口统一使用 `week-grid`。
- `GET /api/schedule-lookup` 直接读取 `audit_courses` 全校课程快照：教室先精确匹配、未命中再模糊匹配；教师姓名按分隔后的完整姓名匹配。查询不访问教务。
- 共享课表返回值包含目录更新时间；目录超过 36 小时未更新时标记 stale。目录为空时返回 pending 并提示先完成同步。

### 4. 蹭课目录

- 后端按学期抓取全校课表并原子替换 audit_courses。
- 每日 00:05 检查目录版本；管理员也可主动触发。
- 候选目录支持版本校验和分片下载。
- 查询支持课程、教师、教室、星期和节次组合过滤。
- 收藏写入 audit_favorites，并保持 student_id 隔离。

课程单元格按“课程名列 + 上课时间列”解析。班级、教师、周次和教室允许多行、多值；显示层可聚合，查询索引使用拆分结果。

### 5. 导师与教师目录

- `GET /api/mentors/meta` 返回教师总数、导师数量、学院/职称/导师类型计数和更新时间。
- `GET /api/mentors/search` 支持关键词、学院、导师类型、职称和 `mentor_only` 分页筛选，只读取 `mentors`。
- 服务端启动时立即同步一次，之后每天 `00:15` 同步；管理员可触发增量或强制全量同步。
- 教师唯一键为 `siteId:columnId`；同名教师不合并。目录全量读取，详情按新增、主页变化或超过 30 天增量刷新。
- 首次部署使用服务二进制内嵌的 gzip 基线导入；新快照在事务中整体替换，失败时保留旧数据。
- 小程序不直接访问教师主页，只请求本服务。详见 [导师与教师目录](../product/mentor-directory-2026-12-08.md)。

### 6. 通识选修课大纲

- 管理员通过 `/api/admin/general-education-sync` 触发共享目录刷新。
- 开启 `GENERAL_EDUCATION_SYNC` 时，每日 00:10 检查目录是否缺失或超过 24 小时未更新。
- 后端遍历教务“通识选修课大纲查询”的全部分页，当前实测每页 20 门、共 13 页。
- 目录写入 `general_education_syllabi`；只有所有页面完整解析后才事务替换，失败时保留旧目录。
- `GET /api/general-education-courses` 按学期、关键词和分页返回目录。
- `GET /api/general-education-syllabus?course_code=...` 按需读取课程详情页并缓存，避免刷新目录时一次请求数百个详情页。

### 7. 校园服务

- `GET /api/campus-services` 与 `GET /api/campus-services/:id` 公开读取已审核、启用、在有效期内且已配置公开联系方式的校园服务；当前不依赖教务或外部上游。
- 服务列表不返回联系字段，详情返回管理员配置的微信号或 QQ 号及添加提示；用户复制号码后前往对应 App 添加，无需登录。
- `POST /api/campus-services/:id/leads` 已停止写入并返回 `410`，避免旧客户端继续收集联系方式。
- 服务保存在 `campus_services`；历史用户线索保留在 `campus_service_leads`，默认 30 天后由每日 03:30 清理任务删除。
- 管理后台可维护服务、审核/上架状态、公开联系方式和历史咨询线索；首期没有支付、商户自助账号或小程序交易。
- 小程序在“课业”分组前三位提供“校园卡”“考研保研”“复习资料”三个独立功能卡入口，分别进入 `services-operator`、`services-consultation`、`services-materials` 二级页；三页复用同一 `campus-services-view`，通过 `preset-category` 固定分类并隐藏分类导航。旧 `services` 聚合路由继续保留兼容。
- 公开接口接受只读查询分组 `consultation`，按 `exam + graduate` 合并返回考研与保研服务；数据库仍只保存 `operator|materials|exam|graduate`，管理后台分类不变。
- 电话卡服务在 `campus_services.offer_plans` 保存结构化套餐数组；公开详情返回套餐名称、流量、宽带和权益。小程序电话卡分类只渲染套餐卡片与联系方式，不显示通用服务内容、资质说明、适用人群、有效期或办理须知。
- 所有校园服务支持第一、第二联系方式，可同时公开微信号和 QQ 号；小程序详情底部按实际配置并排渲染复制按钮，单项自动占满整行。

### 8. 外部请求错误

- JSON 错误统一返回 `success=false`、稳定 `code`、`message`、`retryable` 和 `rid`。
- 教务错误按会话、验证码、超时、客户端取消、上游 HTTP、页面格式、网络和数据库错误分类；未知教务异常默认 `JWC_UPSTREAM_ERROR`。
- 详细日志包含脱敏学号、操作名、状态码和清洗后的底层错误，不记录密码、Cookie、Token、完整响应正文或带查询参数的 URL。
- 考试刷新以有效 HTML 空表作为 0 场考试；JSON 补充接口失败不会覆盖已确认的 HTML 结果。

### 9. 复习资料库

- `campus_materials` 以资料为主数据，保存名称、价格分、说明、启用和排序；`campus_material_tags` 保存学院/专业多标签。
- `GET /api/campus-materials` 支持名称模糊搜索、学院多选和专业多选；同类型标签为 OR，不同类型为 AND。
- `GET /api/campus-materials/meta` 返回启用资料的学院/专业标签计数和共享联系方式。
- `GET /api/campus-materials/:id` 返回单份资料详情；联系方式同时支持微信号和 QQ 号。
- 管理员通过独立“复习资料”标签页维护资料和标签，联系方式保存在 `settings.campus_material_contact_v1`。
- 期末复习分类在新资料库有数据时使用资料检索界面；其他校园服务分类保持原服务模型。

## 六、提醒

考试提醒和成绩提醒共用订阅基础设施，但分别记录额度和模板。

课程生命周期：

1. 从用户课表和培养方案识别课程结课时间与考核方式。
2. 考试课结课后等待考试安排，考试结束后进入成绩检测。
3. 考查课结课后直接进入成绩检测。
4. 只有拥有对应订阅额度的用户才进入提醒池。
5. 同课程名、同教师的用户可共享一次教务成绩探测，但发送前仍按用户实际成绩确认。
6. 同名课程教师冲突时标记歧义，不自动跨教师匹配。

成绩检测从开始日起最多 28 天：

- 第 1 至 7 天：10:00、14:00、18:00
- 第 8 至 21 天：06:00 至 23:00 每小时
- 第 22 至 28 天：10:00、14:00、18:00
- 超过 28 天仍无成绩则停止

微信个人主体小程序使用一次性订阅，每次发送消耗一个额度。

## 七、接口契约

所有受保护接口使用请求头 X-Auth-Token。JSON 响应保持 success、message 和既有业务字段，错误使用 400、401、403、404、409、429 或 500/502。

### 主要接口

| 分组 | 路径 |
|---|---|
| 登录 | /api/login-webvpn、/api/get-webvpn-captcha、/api/sso-qr/*、/api/logout |
| 状态 | /api/status、/api/prefetch-status、/api/connect-test |
| 课表考试 | /api/courses、/api/exams、/api/refresh-schedule、/api/refresh-exams、/api/refresh-all |
| 成绩 | /api/grades、/api/cet-scores、/api/refresh-grades、/api/refresh-cet |
| 评教 | /api/evaluations、/api/eval-courses、/api/eval-form、/api/submit-eval、/api/jw-proxy |
| 学业 | /api/calendar、/api/programme、/api/profile 及对应 refresh 路由 |
| 已修分类 | /api/course-categories |
| 课表自定义 | /api/schedule-customizations |
| 通识大纲 | /api/general-education-courses、/api/general-education-syllabus |
| 校园服务 | /api/campus-services、/api/campus-services/:id、/api/campus-services/:id/leads |
| 复习资料 | /api/campus-materials、/api/campus-materials/meta、/api/campus-materials/:id |
| 管理资料 | /api/admin/campus-materials、/api/admin/campus-material-contact |
| 空教室 | /api/free-classrooms |
| 教室课表 | /api/classroom-buildings、/api/classroom-schedule、/api/schedule-lookup |
| 导师目录 | /api/mentors/meta、/api/mentors/search |
| 蹭课与教师课表 | /api/audit-courses、/api/audit-options、/api/schedule-lookup、/api/audit-favorites |
| 同步 | /api/sync/versions |
| 订阅 | /api/subscribe/status、/api/subscribe/grant、/api/subscribe/test-send |
| 内容 | /api/feedback、/api/my-feedback、/api/content-board、/api/announcement、/api/gallery-*、/api/font/* |
| 统计 | /api/analytics/events |
| 管理 | /admin、/api/admin/* |

### 旧前端兼容

- GET /api/get-captcha、POST /api/login、POST /api/login-manual 仍存在，但返回“教务直连已下线”。
- POST /api/login-webvpn-manual 仍存在，但返回“无需第二步教务登录”。
- POST /api/get-webvpn-captcha 与新登录流程共用实现，并保留 already_logged_in 字段。
- /api/status 的 features 保留 yjs 等旧前端分支判断字段。
- 研究生登录后 has_courses 与旧实现一致。
- 本科课表必须合并 kbtable 的周次、教室与 dataList 的精确节次；不能只解析 dataList。
- 考试和成绩查询页没有直接数据时，继续回退到 xsksap_list、cjcx_list 列表页。
- 成绩列表没有“绩点”列时 grade_point 写 0，由小程序按成绩计算，不能使用行号兜底。
- 蹭课目录使用“一行一门课、列=星期×大节”的 43 列课程目录结构，并按旧版规则拆分多教师、多班级、多教室和多周次。
- 空列表统一返回 [] 而不是 null，包括收藏、管理端用户详情和考试安排。
- 信息中心使用 settings.content_board_v1 保存公告、竞赛和 QQ 群信息；公告包含类型、优先级、影响范围、处理提示和生效/失效日期；竞赛包含标题、摘要/正文、发布日期、可空截止日期、官方原文链接和启停状态，由管理员后台维护，服务端校验日期与官方 HTTPS 域名，公开接口只返回启用项并按发布日期倒序。/api/announcement 从最新有效公告派生，兼容旧前端；旧版 JSON 无 competitions 时按空数组兼容。更新记录由小程序 utils/changelog.js 代码内置，不依赖后端配置。
- 小程序启动预取通过 /api/sync/versions 比较数据版本，不能只依赖本地 30 天 TTL。

## 八、并发与可靠性

- JW_MAX_CONCURRENT 控制所有教务 HTTP 并发。
- 相同刷新任务使用请求合并，避免同一用户重复访问教务。
- Session 内互斥锁防止同一 Cookie 会话被并发改写。
- HTTP 请求体上限 2MB，并拒绝尾随 JSON。
- 学期、学号、蹭课查询和收藏字段均执行格式与数据库列长度校验。
- 登录、管理端和字体接口有限流。
- TRUSTED_PROXY_HOPS 控制客户端 IP 解析，避免直接使用可伪造的 X-Forwarded-For 首项。
- 管理员令牌带随机 nonce；退出管理端会在当前实例立即撤销该令牌。
- 公开 /metrics 只输出非敏感累计请求数，不暴露实时在线会话数量。
- 后台任务受根 context 管理，停机时等待退出。
- /readyz 同时检查 MySQL 与已配置的 Redis。

当前 container.config.json 固定 maxNum 为 1。若未来横向扩容，需要先把共享缓存、后台任务选主、限流和管理端实时统计迁移到 Redis 或数据库。

## 九、数据库迁移

`internal/migrate` 是唯一 DDL 实现，`cmd/migrate` 负责完整手动迁移：

1. 获取 MySQL 命名锁。
2. 创建缺失表。
3. 增加缺失列和索引。
4. 执行受控数据修复。
5. 校验必需表、列、关键列类型和迁移版本。
6. 全部成功后登记 schema_migrations。

服务启动时会先校验当前 Schema。若数据库处于已知基线 `1000_webgo_schema_v1`、`1001_general_education_syllabi`、`1002_campus_services`、`1003_campus_service_contact`、`1004_campus_materials` 或 `1005_campus_service_offer_plans`，且只缺少登记在 `autoSafeMigrations` 白名单中的增量版本，则获取 MySQL 命名锁后自动执行安全迁移。当前安全链为 `1000→1001_general_education_syllabi→1002_campus_services→1003_campus_service_contact→1004_campus_materials→1005_campus_service_offer_plans→1006_campus_service_secondary_contact→1007_mentor_directory→1008_splash_ad→1009_material_discount_prices`；最后一步为复习资料增加原价和折扣价列，并把旧价格回填到两列。

以下情况禁止自动处理，必须在目标版本容器的 WebShell 中运行完整迁移：

- 数据库缺少 `1000_webgo_schema_v1` 基线或基线结构不完整。
- `schema_migrations` 已登记目标版本，但表、列或索引定义异常。
- 迁移包含大表字段变更、删除操作、不可逆转换或历史数据清洗。
- 迁移白名单没有声明对应的从版本和到版本。

高风险迁移命令：

```bash
set -eu
cd /app
./migrate
exec ./server
```

镜像内提供等价的 `/app/manual-start`。安全自动迁移执行期间 `/readyz` 和业务接口返回 503，迁移完成后自动开放；高风险命令失败时必须立即停止，不得继续启动服务。

container.config.json 只创建数据库，不重复声明业务表。

## 十、生产镜像

Dockerfile 使用 Go 1.26.9 Debian 多阶段构建。最终镜像以非 root 用户运行，并通过文件能力仅授予 server 绑定 80 端口的权限；镜像包含两个 CGO Go 二进制、ddddocr 通用模型、ONNX Runtime 1.23.2 动态库、静态资源、管理端模板、CA 证书和时区数据。

旧 wxcloudrun 下的 Flask 源码、requirements 文件和 Python 测试不会进入最终镜像。OCR 由 Go 进程内的 ONNX Runtime 完成，不依赖 Python。旧代码只用于迁移比对，新增业务应进入 internal 下的 Go 分层。
