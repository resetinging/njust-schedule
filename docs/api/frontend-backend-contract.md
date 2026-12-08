# 前后端接口契约

> 状态：现行
>
> 后端来源：`internal/httpapi/server.go`
>
> 前端来源：`.miniapp/utils/api/*.js`

## 一、前端调用映射

| 模块 | 文件 | 导出函数 | 主要接口组 |
|---|---|---|---|
| analytics | `utils/api/analytics.js` | `trackEvents` | 使用统计与广告事件 |
| audit | `utils/api/audit.js` | `searchAuditCourses`, `listAuditOptions`, `getScheduleLookup`, `listAuditFavorites`, `saveAuditFavorite`, `deleteAuditFavorite` | 蹭课目录、共享教室/教师课表与收藏 |
| auth | `utils/api/auth.js` | `startSsoQr`, `ssoQrStatus`, `ssoQrImageUrl`, `cancelSsoQr`, `logout`, `loginWebvpn`, `deleteCredential` | 登录、二维码和退出 |
| campus-materials | `utils/api/campus-materials.js` | `listCampusMaterials`, `getCampusMaterialMeta`, `getCampusMaterial` | 复习资料 |
| campus-services | `utils/api/campus-services.js` | `listCampusServices`, `getCampusService` | 校园服务 |
| eval | `utils/api/eval.js` | `getEvalBatches`, `refreshEvaluations`, `getEvalCourses`, `getEvalForm`, `submitEval` | 评教 |
| exams | `utils/api/exams.js` | `getExams`, `refreshExams`, `getYjsExams` | 考试与研究生考试 |
| feedback | `utils/api/feedback.js` | `getAnnouncement`, `getContentBoard`, `submitFeedback`, `getMyFeedback`, `markFeedbackRead` | 公告、内容中心和反馈 |
| freeclass | `utils/api/freeclass.js` | `getFreeClassrooms`, `getClassroomBuildings`, `getClassroomSchedule` | 空教室与教室课表 |
| gallery | `utils/api/gallery.js` | `baseUrl`, `getGalleryImageUrl`, `getGalleryImages`, `getGalleryImagesFlex`, `getGalleryImageMeta`, `getGalleryImagePart`, `getGalleryImage` | 校园图鉴 |
| grades | `utils/api/grades.js` | `getGrades`, `refreshGrades`, `getCetScores`, `refreshCet`, `getYjsGrades` | 成绩、四六级和研究生成绩 |
| library | `utils/api/library.js` | `searchLibraryBooks`, `getLibraryBookItems` | 图书馆库存 |
| mentors | `utils/api/mentors.js` | `getMentorMeta`, `searchMentors` | 导师与教师目录 |
| refresh | `utils/api/refresh.js` | `refreshAll` | 全量刷新 |
| schedule | `utils/api/schedule.js` | `getCourses`, `refreshSchedule` | 课表 |
| schedule-customization | `utils/api/schedule-customization.js` | `getScheduleCustomizations`, `saveScheduleCustomizations` | 课表本地覆盖 |
| settings | `utils/api/settings.js` | `getStatus`, `testConnection`, `getDataRefreshStatus`, `setSemester`, `clearData`, `getSemesters`, `saveSettings` | 状态与设置 |
| splash | `utils/api/splash.js` | `getSplash`, `getSplashImageUrl` | 冷启动开屏广告 |
| study | `utils/api/study.js` | `getCalendar`, `refreshCalendar`, `getProgramme`, `refreshProgramme`, `getGeneralEducationCourses`, `getGeneralEducationSyllabus`, `getCourseCategories` | 校历、培养方案和通识目录 |
| subscribe | `utils/api/subscribe.js` | `getSubscribeStatus`, `grantSubscribe`, `sendSubscribeTest` | 订阅消息 |
| sync | `utils/api/sync.js` | `getSyncVersions` | 轻量数据版本 |

## 二、系统与页面

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/` | 公开 | 浏览器 | 服务入口 |
| GET | `/healthz` | 公开 | 运维 | 存活检查 |
| GET | `/readyz` | 公开 | 运维 | 数据库和迁移就绪检查 |
| GET | `/metrics` | 公开 | 监控 | 基础请求指标 |
| GET | `/favicon.ico` | 公开 | 浏览器 | 站点图标 |
| GET | `/admin` | 公开页面 | 管理员浏览器 | 管理控制面板 |
| GET | `/admin/` | 公开页面 | 管理员浏览器 | 跳转 `/admin` |
| GET | `/static/:path*` | 公开 | 管理页/资源 | 静态文件 |

## 三、登录与会话

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/get-captcha` | 公开 | 无 | 已下线兼容占位 |
| POST | `/api/login` | 公开 | 无 | 旧教务直连，已下线 |
| POST | `/api/login-manual` | 公开 | 无 | 旧教务直连，已下线 |
| POST | `/api/get-webvpn-captcha` | 公开 | 旧客户端 | 兼容登录入口 |
| POST | `/api/login-webvpn-manual` | 公开 | 旧客户端 | 返回改用一步登录 |
| POST | `/api/login-webvpn` | 公开 | `api.loginWebvpn` | 智慧理工 SSO 登录 |
| POST | `/api/resume-session` | 恢复令牌 | `api.autoRelogin` | 用设备恢复令牌复用持久教务 Cookie 建立新会话 |
| POST | `/api/sso-qr/start` | 公开 | `api.startSsoQr` | 创建扫码会话 |
| GET | `/api/sso-qr/image` | 公开 | `api.ssoQrImageUrl` | 二维码图片 |
| GET | `/api/sso-qr/status` | 公开 | `api.ssoQrStatus` | 轮询扫码状态 |
| POST | `/api/sso-qr/cancel` | 公开 | `api.cancelSsoQr` | 取消扫码会话 |
| POST | `/api/logout` | 学生会话，可选 | `api.logout` | 销毁服务端会话 |
| DELETE | `/api/credentials` | 删除凭证 | `api.deleteCredential` | 删除保存的加密密码 |

登录请求：

```json
{
  "student_id": "924100000000",
  "password": "password",
  "remember": true
}
```

成功响应包含 `token`、`student_id`、`student_name`、`semester`、`login_method`、
`account_type`、`role`、`capabilities`、`credential_saved`、
`credential_delete_token`、`session_recovery_token` 和
`session_recovery_expires_at`。`session_recovery_token` 只在签发时返回一次，小程序本地保存
原始值，数据库只保存加密后的摘要和到期时间。

设备恢复请求：

```json
{
  "student_id": "924100000000",
  "recovery_token": "opaque-device-token"
}
```

恢复成功响应与登录成功响应同构，但不会轮换恢复令牌；恢复令牌无效、教务 Cookie
过期或会话不可用时返回 401，错误码分别为 `SESSION_RECOVERY_INVALID`、
`JWC_SESSION_EXPIRED` 或 `SESSION_RECOVERY_UNAVAILABLE`。

退出请求可携带当前学号和恢复令牌：

```json
{
  "student_id": "924100000000",
  "recovery_token": "opaque-device-token"
}
```

退出会删除当前 `X-Auth-Token` 会话并撤销该学号的设备恢复令牌，但保留加密密码和
持久教务 Cookie。管理员删除在线会话时同样撤销恢复令牌，不删除教务 Cookie。

## 四、状态与设置

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/status` | 可选学生会话 | `api.getStatus` | 会话、缓存和账号状态 |
| GET | `/api/prefetch-status` | 学生会话 | `api.getDataRefreshStatus` | 轻量刷新状态 |
| GET | `/api/connect-test` | 公开 | `api.testConnection` | 服务端探测智慧理工连通性 |
| GET | `/api/settings` | 可选学生会话 | `api.getSemesters`, `api.saveSettings` 前读取 | 当前设置和学期列表 |
| POST | `/api/settings` | 学生会话 | `api.saveSettings` | 保存设置 |
| GET | `/api/semesters` | 可选学生会话 | 兼容调用 | 学期列表 |
| POST | `/api/semester` | 学生会话 | `api.setSemester` | 切换当前学期 |
| POST | `/api/clear-data` | 学生会话 | `api.clearData` | 清理个人教务缓存 |

`/api/status` 的 `logged_in` 是布尔值；网络错误或 5xx 不应被前端解释成会话失效。
当前 `api_version=8`，能力列表包含 `credential_relogin`、`session_recovery`、
`schedule_lookup` 和 `mentor_directory`。

## 五、课表、考试与刷新

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/courses` | 学生会话 | `api.getCourses` | 本科课表快照 |
| GET | `/api/exams` | 学生会话 | `api.getExams` | 本科考试安排 |
| POST | `/api/refresh-schedule` | 学生会话 | `api.refreshSchedule` | 实时刷新课表 |
| POST | `/api/refresh-exams` | 学生会话 | `api.refreshExams` | 实时刷新考试 |
| POST | `/api/refresh-all` | 学生会话 | `api.refreshAll` | 全量实时刷新 |
| GET | `/api/yjs/courses` | 研究生会话 | 研究生分支 | 研究生课表 |
| GET | `/api/yjs/exams` | 研究生会话 | `api.getYjsExams` | 研究生考试 |

课表和考试查询通常携带 `semester=YYYY-YYYY-N`。刷新接口仅确认刷新结果，调用方随后重新
获取对应查询接口。

## 六、成绩与评教

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/grades` | 学生会话 | `api.getGrades` | 本科成绩；支持 `semester=__all__` |
| POST | `/api/refresh-grades` | 学生会话 | `api.refreshGrades` | 实时刷新成绩 |
| GET | `/api/cet-scores` | 学生会话 | `api.getCetScores` | 四六级成绩 |
| POST | `/api/refresh-cet` | 学生会话 | `api.refreshCet` | 实时刷新四六级 |
| GET | `/api/yjs/grades` | 研究生会话 | `api.getYjsGrades` | 研究生成绩与学分 |
| GET | `/api/evaluations` | 学生会话 | `api.getEvalBatches` | 评教批次 |
| POST | `/api/refresh-evaluations` | 学生会话 | `api.refreshEvaluations` | 刷新评教批次 |
| GET | `/api/eval-courses` | 学生会话 | `api.getEvalCourses` | 评教课程列表 |
| GET | `/api/eval-form` | 学生会话 | `api.getEvalForm` | 评教表单 |
| POST | `/api/submit-eval` | 学生会话 | `api.submitEval` | 提交评教 |
| POST | `/api/jw-proxy` | 学生会话 | 旧兼容调用 | 固定教务代理；新代码优先使用具体接口 |
| GET | `/proxy/jw/:target_path*` | 学生会话 | 浏览器兼容代理 | 只读教务资源代理 |
| POST | `/proxy/jw/:target_path*` | 学生会话 | 浏览器兼容代理 | 教务表单代理 |

本科 GPA 在小程序端计算：档案 GPA 合并同课程并取最高成绩，保研 GPA 取首次成绩，
每门课程学分只计一次。研究生成绩只展示原始明细。

## 七、校历、培养方案与课表覆盖

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/calendar` | 学生会话 | `api.getCalendar` | 教学周历 |
| POST | `/api/refresh-calendar` | 学生会话 | `api.refreshCalendar` | 实时刷新校历 |
| GET | `/api/programme` | 学生会话 | `api.getProgramme` | 培养方案 |
| POST | `/api/refresh-programme` | 学生会话 | `api.refreshProgramme` | 实时刷新培养方案 |
| GET | `/api/profile` | 学生会话 | 学籍信息调用 | 学籍信息 |
| POST | `/api/refresh-profile` | 学生会话 | 学籍刷新 | 实时刷新学籍 |
| GET | `/api/course-categories` | 公开 | `api.getCourseCategories` | 通识课程分类快照 |
| GET | `/api/schedule-customizations` | 学生会话 | `api.getScheduleCustomizations` | 课表覆盖和自定义课程 |
| PUT | `/api/schedule-customizations` | 学生会话 | `api.saveScheduleCustomizations` | 版本化保存；冲突返回 409 |
| GET | `/api/general-education-courses` | 公开 | `api.getGeneralEducationCourses` | 通识选修目录 |
| GET | `/api/general-education-syllabus` | 公开 | `api.getGeneralEducationSyllabus` | 通识课程大纲 |

`/api/calendar` 不接受缓存占位值 `default`、`undefined` 或 `null`。无有效学期时调用方应
省略 `semester` 参数，由后端选择当前学期。

## 八、空教室、蹭课与图书馆

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/free-classrooms` | 学生会话 | `api.getFreeClassrooms` | 共享空教室快照，支持 `date=YYYY-MM-DD` |
| GET | `/api/audit-courses` | 学生会话 | `api.searchAuditCourses` | 蹭课目录查询 |
| GET | `/api/schedule-lookup` | 学生会话 | `api.getScheduleLookup` | 按教室或教师查询共享课程目录生成的整周课表 |
| GET | `/api/classroom-buildings` | 学生会话 | `api.getClassroomBuildings` | 教室楼栋 |
| GET | `/api/classroom-schedule` | 学生会话 | `api.getClassroomSchedule` | 教室整周课表 |
| GET | `/api/library/search` | 学生会话 | `api.searchLibraryBooks` | 图书馆书目检索 |
| GET | `/api/library/item` | 学生会话 | `api.getLibraryBookItems` | 单本馆藏明细 |
| GET | `/api/mentors/meta` | 学生会话 | `api.getMentorMeta` | 导师目录学院、职称、类型计数 |
| GET | `/api/mentors/search` | 学生会话 | `api.searchMentors` | 导师与教师目录分页筛选 |
| GET | `/api/audit-options` | 学生会话 | `api.listAuditOptions` | 蹭课筛选项 |
| GET | `/api/audit-favorites` | 学生会话 | `api.listAuditFavorites` | 收藏蹭课 |
| POST | `/api/audit-favorites` | 学生会话 | `api.saveAuditFavorite` | 保存收藏 |
| DELETE | `/api/audit-favorites/:favoriteID` | 学生会话 | `api.deleteAuditFavorite` | 删除收藏 |

空教室、蹭课目录和图书馆书目使用服务端共享缓存；图书馆详情按需访问公共 OPAC。
`/api/free-classrooms` 传入 `date` 时由后端按教学第一周自动换算星期和周次；
日期早于第一周或超过第 30 周返回 400。旧客户端的 `weekday`、`week` 参数继续兼容。
`/api/schedule-lookup` 使用 `type=room|teacher`、`value` 和可选 `semester` 查询。
成功响应包含 `entries`、`count`、`catalog_count`、`updated_at`、`pending` 和
`stale`；`pending=true` 表示全校课程目录尚未同步，`stale=true` 表示目录超过 36
小时未更新。查询本身只读取 `audit_courses`，不访问教务。

`/api/mentors/meta` 和 `/api/mentors/search` 只读取 `mentors` 表。搜索支持
`keyword`、`department`、`mentor_type`、`career`、`career_group`、`mentor_only`、
`page` 和 `page_size`；`career_group` 取值为 `正高级`、`副高级`、`中级` 或
`初级及其他`。`mentor_only` 默认开启，传 `0` 可查询全部教师。目录超过 36 小时未更新时
返回 `stale=true`。小程序刷新只重新查询本服务，不触发教师主页同步。

## 九、校园服务、复习资料与内容

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/campus-services` | 公开 | `api.listCampusServices` | 已启用校园服务 |
| GET | `/api/campus-services/:serviceID` | 公开 | `api.getCampusService` | 服务详情和联系方式 |
| POST | `/api/campus-services/:serviceID/leads` | 公开 | 旧客户端 | 已停用，固定返回 410 |
| GET | `/api/campus-materials/meta` | 公开 | `api.getCampusMaterialMeta` | 学院/专业标签与共享联系方式 |
| GET | `/api/campus-materials/:materialID` | 公开 | `api.getCampusMaterial` | 单份资料详情 |
| GET | `/api/campus-materials` | 公开 | `api.listCampusMaterials` | 名称、学院、专业组合检索 |
| GET | `/api/sync/versions` | 学生会话 | `api.getSyncVersions` | 个人数据版本 |
| POST | `/api/feedback` | 学生会话 | `api.submitFeedback` | 提交反馈 |
| GET | `/api/my-feedback` | 学生会话 | `api.getMyFeedback` | 我的反馈 |
| POST | `/api/my-feedback/read` | 学生会话 | `api.markFeedbackRead` | 标记回复已读 |
| GET | `/api/announcement` | 公开 | `api.getAnnouncement` | 当前公告 |
| GET | `/api/content-board` | 公开 | `api.getContentBoard` | 公告、更新日志和竞赛 |
| GET | `/api/splash` | 公开 | `api.getSplash` | 开屏广告是否启用、图片路径、按钮与时长 |
| GET | `/api/splash/image` | 公开 | `api.getSplashImageUrl` | 开屏图片二进制 |

服务列表不返回联系方式；服务详情返回管理配置的微信/QQ。复习资料列表返回启用资料的
`original_price_cents`、`discount_price_cents`、实际成交价 `price_cents` 和标签，详情返回完整说明与联系方式。`/api/campus-services` 的 `category`
除存储分类 `operator|materials|exam|graduate` 外，还接受只读查询分组
`consultation`；该分组按 `exam + graduate` 返回“考研保研”，不写回数据库。

## 十、图鉴、字体、订阅与统计

| HTTP | 路由 | 鉴权 | 前端/调用方 | 说明 |
|---|---|---|---|---|
| GET | `/api/gallery-images` | 公开 | `api.getGalleryImages` | 校园图鉴图片清单 |
| GET | `/api/gallery-image` | 公开 | `api.getGalleryImage` | 完整图片 |
| GET | `/api/gallery-image-meta` | 公开 | `api.getGalleryImageMeta` | 图片分片元数据 |
| GET | `/api/gallery-image-part` | 公开 | `api.getGalleryImagePart` | 图片分片 |
| GET | `/api/font/pixel` | 公开 | 字体资源 | 像素字体二进制 |
| GET | `/api/font/pixel.json` | 公开 | 字体资源 | 像素字体元数据 |
| POST | `/api/font/subset` | 公开 | 字体子集 | 生成字体子集 |
| GET | `/api/font/list` | 公开 | 字体资源 | 字体列表 |
| POST | `/api/subscribe/grant` | 学生会话 | `api.grantSubscribe` | 上报订阅授权额度 |
| GET | `/api/subscribe/status` | 学生会话 | `api.getSubscribeStatus` | 订阅额度状态 |
| POST | `/api/subscribe/test-send` | 学生会话 | `api.sendSubscribeTest` | 发送测试订阅消息 |
| POST | `/api/analytics/events` | 公开 | `api.trackEvents` | 匿名使用与广告事件 |

图片接口可能返回二进制内容；小程序通过受控直链或分片接口读取。字体子集接口限制字符
数量和请求大小。

## 十一、管理员接口

以下接口统一要求 `X-Admin-Token`。

| HTTP | 路由 | 前端/调用方 | 说明 |
|---|---|---|---|
| POST | `/api/admin/login` | 管理页 | 管理员登录 |
| POST | `/api/admin/logout` | 管理页 | 注销管理员 token |
| GET | `/api/admin/check` | 管理页 | 校验登录状态 |
| GET | `/api/admin/summary` | 管理页 | 总览统计 |
| GET | `/api/admin/users` | 管理页 | 用户列表 |
| GET | `/api/admin/users/:sid` | 管理页 | 用户详情 |
| GET | `/api/admin/stats/grades` | 管理页 | 成绩统计 |
| GET | `/api/admin/requests` | 管理页 | 最近请求明细 |
| GET | `/api/admin/sessions` | 管理页 | 在线会话 |
| DELETE | `/api/admin/sessions/:sid` | 管理页 | 删除会话和设备恢复令牌，不删除密码/Cookie |
| GET | `/api/admin/audit-status` | 管理页 | 蹭课目录同步状态 |
| POST | `/api/admin/audit-sync` | 管理页 | 主动刷新蹭课目录 |
| GET | `/api/admin/mentors/status` | 管理页 | 导师目录同步状态 |
| POST | `/api/admin/mentors/sync` | 管理页 | 增量同步；请求体 `{"force":true}` 时强制抓取全部详情 |
| GET | `/api/admin/general-education-status` | 管理页 | 通识目录同步状态 |
| POST | `/api/admin/general-education-sync` | 管理页 | 主动刷新通识目录 |
| GET | `/api/admin/stats/requests` | 管理页 | 请求聚合 |
| GET | `/api/admin/analytics` | 管理页 | 使用与广告分析 |
| GET | `/api/admin/announcement` | 管理页 | 读取公告 |
| POST | `/api/admin/announcement` | 管理页 | 保存公告 |
| GET | `/api/admin/content-board` | 管理页 | 读取内容中心 |
| POST | `/api/admin/content-board` | 管理页 | 保存内容中心 |
| GET | `/api/admin/splash` | 管理页 | 读取开屏广告配置与图片路径 |
| POST | `/api/admin/splash` | 管理页 | 保存启用状态、按钮文案/目标和展示时长 |
| POST | `/api/admin/splash/image` | 管理页 | 上传 JPG/PNG 开屏图片（最大 6MB） |
| DELETE | `/api/admin/splash/image` | 管理页 | 删除开屏图片 |
| GET | `/api/admin/campus-services` | 管理页 | 校园服务列表 |
| POST | `/api/admin/campus-services` | 管理页 | 整体替换校园服务 |
| GET | `/api/admin/campus-service-leads` | 管理页 | 历史线索 |
| POST | `/api/admin/campus-service-leads/:leadID/reveal` | 管理页 | 解密历史联系方式 |
| POST | `/api/admin/campus-service-leads/:leadID/status` | 管理页 | 更新线索状态 |
| GET | `/api/admin/campus-materials` | 管理页 | 复习资料列表 |
| POST | `/api/admin/campus-materials` | 管理页 | 整体替换复习资料 |
| POST | `/api/admin/campus-material-contact` | 管理页 | 保存资料共享联系方式 |
| GET | `/api/admin/freeclass-account` | 管理页 | 空教室服务账号状态 |
| POST | `/api/admin/freeclass-account` | 管理页 | 保存空教室服务账号 |
| POST | `/api/admin/fetch-names` | 管理页 | 批量补全姓名 |
| GET | `/api/admin/feedback` | 管理页 | 反馈列表 |
| POST | `/api/admin/feedback/:fid` | 管理页 | 更新反馈状态 |
| DELETE | `/api/admin/feedback/:fid` | 管理页 | 删除反馈 |
| POST | `/api/admin/feedback/:fid/reply` | 管理页 | 回复反馈 |
| GET | `/api/admin/material-source-stats` | 管理页 | 聚合学院、专业和课程来源 |

管理端保存接口通常执行整体替换。调用前必须携带完整现有列表，避免删除未提交条目。

## 十二、兼容与下线

- `/api/get-captcha`、`/api/login`、`/api/login-manual` 保留路由但返回已下线提示。
- `/api/login-webvpn-manual` 不再接受第二步教务密码。
- `/api/get-webvpn-captcha` 与新登录流程共用实现，仅用于旧客户端兼容。
- `/api/campus-services/:serviceID/leads` 固定返回 410，校园服务改为直接展示联系方式。
- `/api/jw-proxy` 和 `/proxy/jw/*` 仅用于受控教务页面兼容，不应新增业务依赖。

## 十三、错误与重试

- 401：学生/管理员 token 失效，或教务会话失效；前端可自动重登一次。
- 403：无权限或上游拒绝。
- 409：课表自定义版本冲突，必须重新拉取后合并。
- 429：登录、二维码、管理端或连接测试触发限流；应遵守冷却。
- 502：教务/公共上游页面、HTTP 或网络异常。
- 504：上游请求超时。
- `JWC_LOGIN_PAGE_UNAVAILABLE`：智慧理工登录页临时异常，可重试，不消耗密码失败额度。
- `JWC_SESSION_EXPIRED`：教务会话过期，前端触发自动重登后重试原请求。

## 十四、覆盖校验

在仓库根目录执行：

```bash
python tools/check_api_docs.py
```

脚本检查：

1. `server.go` 中每个路由都出现在本文档。
2. 每个小程序 API 模块和导出函数都出现在前端映射表。
