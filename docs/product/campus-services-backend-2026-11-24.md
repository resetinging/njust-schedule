# 校园服务后端（2026-11-24）

> 状态：2026-12-01 电话卡改为结构化套餐，所有校园服务支持双联系方式；停止新增用户咨询线索；当前改动已推送，尚未发布体验版。
> 本文不记录真实商家、学生联系方式、Cookie、Token 或管理员口令。

## 1. 范围

校园服务是独立于公告、图书馆和教务数据的校园服务模块，首期支持：

- `operator`：运营商校园套餐
- `materials`：复习资料
- `graduate`：保研咨询
- `exam`：考研培训
- `consultation`：公开查询分组，合并 `exam + graduate`，不作为数据库存储分类

当前提供服务展示、管理员微信号/QQ 号公开和直接联系，不提供小程序内支付、电话卡实名办理、课程播放或资料下载。

## 2. 数据库

当前迁移版本：`1009_material_discount_prices`；本文详述的校园服务结构从 `1006_campus_service_secondary_contact` 起稳定。

新增两张表：

- `campus_services`：管理员维护的服务分类、商家、标题、摘要、详情、人群、价格说明、校区、资质说明、两组公开联系类型/号码、联系提示、电话卡套餐、合作标记、审核状态、上下架状态、排序和有效期。
- `campus_service_leads`：改版前的历史咨询线索，包含服务 ID、联系方式密文、脱敏值、去重键、授权版本、状态、管理员备注和过期时间；当前不再新增。

`1003_campus_service_contact` 只增加三个可空默认字段，已登记为 `1002_campus_services` 到 `1003_campus_service_contact` 的安全白名单增量迁移；未知基线或结构异常仍要求手动运行目标镜像内的 `/app/migrate`。

`1005_campus_service_offer_plans` 在 `campus_services` 增加可空 `MEDIUMTEXT offer_plans`，保存电话卡套餐 JSON 数组。每个套餐只包含名称、流量文案、宽带文案和权益字符串，不保存办理须知。

`1006_campus_service_secondary_contact` 增加可选的 `secondary_contact_type` 和 `secondary_contact_value`，使服务可同时公开微信号与 QQ 号；第一联系方式仍用于公开筛选和兼容旧客户端。

## 3. 公开接口

### GET `/api/campus-services`

公开读取已审核、已启用、已配置公开联系方式、已进入开始日期且未过期的服务。参数：

- `category`：可选，存储分类为 `operator|materials|exam|graduate`；公开查询还可传只读分组 `consultation`，按 `exam + graduate` 合并“考研保研”。
- `campus`：可选，`all|nanjing|jiangyin`。
- `page`：默认 1。
- `page_size`：默认 20，最大 50。

返回 `services/page/page_size/total/has_more`。列表 DTO 不包含 `verified`、`enabled`、内部排序字段和任何联系字段。

### GET `/api/campus-services/:id`

返回单个公开服务，包含第一联系方式 `contact_type/contact_value`、可选第二联系方式 `secondary_contact_type/secondary_contact_value`、共享 `contact_note` 和 `offer_plans`；不存在、未审核、已下架、已过期或未配置第一联系方式统一返回 404。电话卡前端只使用 `offer_plans` 与联系方式，其他详情字段保持兼容但不展示。

### POST `/api/campus-services/:id/leads`

已停止接收用户联系方式，统一返回 `410 Gone`。历史线索继续按原 30 天期限由每日 03:30 任务清理（服务启动时补跑一次）。

## 4. 管理员接口

- `GET /api/admin/campus-services`：读取全部服务，包含审核、上下架、排序和有效期。
- `POST /api/admin/campus-services`：事务保存完整服务列表；未出现在列表中的服务被删除。
- `GET /api/admin/campus-service-leads`：读取历史咨询线索，联系方式只返回脱敏值。
- `POST /api/admin/campus-service-leads/:id/reveal`：解密查看完整联系方式，只记录线索 ID 和 request ID，不记录联系方式。
- `POST /api/admin/campus-service-leads/:id/status`：更新 `new|contacted|converted|invalid` 和最多 300 字管理员备注。

服务上架前必须完成审核并配置有效的第一联系方式。第二联系方式可选，但填写时必须同时选择类型和号码，并分别通过微信号或 QQ 号校验。电话卡上架前至少配置一个套餐，单个服务最多 6 个套餐；套餐名称和流量不能为空，每个套餐最多 6 条权益。微信号限制为 3-40 位字母、数字、下划线或短横线，QQ 号限制为 5-12 位数字；服务文案拒绝“保过”“保上岸”“内部名额”“代考”“卖答案”等不允许的承诺，并拒绝 HTML 控制字符。

## 5. 管理后台

控制面板新增“校园服务”页签：

- 所有分类支持可选第二联系方式；服务新增、编辑、删除、分类、校区、价格、有效期、排序、联系类型、联系号码和添加提示。
- `operator` 分类可新增、编辑和删除结构化套餐；套餐字段为名称、流量、宽带和其他权益。
- 合作推广、审核完成和上架三个独立开关。
- 历史咨询线索按状态读取，脱敏查看和按需解密查看联系方式。
- 更新历史线索跟进状态和内部备注。

## 6. 数据与合规边界

- 服务列表不包含联系字段；详情只公开管理员主动配置的微信号或 QQ 号。
- 不再收集用户手机号、微信号或补充说明；历史线索仅用于完成既有跟进并在保留期结束后清理。
- 不读取成绩、课表或考试数据来推断服务推荐，不做学业画像定向。
- 不向商家开放小程序管理后台，首期由管理员统一运营和跟进。
- 管理员查看历史线索完整联系方式不写入永久审计表，只写运行日志中的线索 ID 与 request ID；后续需要团队多管理员时再增加持久审计。
- 真实商家资质文件不进入本表；首期只保存审核状态和可公开的资质说明。

## 7. 测试

- `internal/campus`：服务字段、日期、HTML、违规承诺、手机号和微信号规范化。
- `internal/store`：公开筛选与分页、`consultation` 合并查询、重复线索、过期清理。
- `internal/httpapi`：公开 DTO 不泄漏管理字段、未知分类拒绝、后台保存前校验、咨询授权校验。
- `internal/migrate`：`1000→1001→1002→1003→1004→1005→1006→1007→1008→1009` 连续安全迁移、旧基线校验和完整 Schema。
- 全量 `go test ./...`、`go vet ./...`、`node --check wxcloudrun/static/js/admin.js`。

## 8. 当前限制

- 小程序入口、服务簿、详情和微信号/QQ 号复制已接入，详见 [campus-services-frontend-2026-11-24.md](campus-services-frontend-2026-11-24.md)。
- 未接入微信支付、订单、退款、电话卡实名、资料下载和课程播放。
- 未实现二维码图片上传，当前只支持复制微信号或 QQ 号。
- 未实现商家自助账号、持久化管理员审计和多实例后台任务选主。
- 无正式商家数据时管理页为空，不预置示例服务。
