# 课表能力增强（2026-11-30）

> 状态：现行，v1.12.0 本地实现，尚未部署/发布。

## 已修课程汇总

- 入口并入“学分与已修”，与原培养方案学分进度组成双视图。
- 数据源为已有全量成绩快照，不新增个人教务请求。
- 同一课程号的正考、补考和重修合并，取最高可折算成绩，只累计一次学分。
- 课程性质来自成绩字段；通识选修二级类别来自后端内置的 `xxk-2026-v1` 快照。
- 分类先按课程号精确匹配，再按规范化课程名回退；歧义索引不参与猜测。
- 分类接口失败时保留课程性质分组，通识课程进入“未分类”，不会丢课程。

## 教室与教师整周课表

- 空教室结果只展示空闲教室，不再点击房间打开排课。
- 空教室查询使用日历日期选择并支持今天/明天；后端按教学第一周自动换算星期和周次，前端不再显示星期、周次筛选。
- 功能页新增“教室课表”和“教师课表”两个独立入口，结果复用主页 `week-grid`。
- 教室课表和教师课表查询后都在结果区提供日历选择，点任意日期自动换算教学周，支持月份前后切换并一键回到本周，切换时不重复请求服务端。
- 两项查询优先复用 `audit_courses` 全校课程快照：
  - 教室按完整名称精确匹配，未命中时允许部分名称匹配。
  - 教师按逗号、顿号等分隔后的完整姓名匹配。
  - 查询直接返回课程、教师、教室、周次、星期和起止节次。
- 新增统一接口 `GET /api/schedule-lookup?type=room|teacher&value=...`。
- 查询不在用户请求线程访问教务；目录为空时返回 `pending=true`，超过 36 小时未更新时返回 `stale=true`。
- 现有 `GET /api/classroom-buildings`、`GET /api/classroom-schedule` 保留为教室实时兜底能力；其查询字段继续与教务 iframe 保持一致：`xnxqh / xqid / jzwid / zc1 / zc2 / xq / xq2 / jc1 / jc2`。

## 课程覆盖与备注

- 教务课程可以覆盖名称、教师、地点、星期、开始节次、结束节次、周次类型和备注。
- 自定义课程支持整学期备注与按周备注。
- 数据键为 `schedule_customizations:<semester>`，沿用 `user_settings`，无数据库迁移。
- 文档带单调递增 `version`；保存使用事务内 `SELECT ... FOR UPDATE` 比较旧值，冲突返回 409。
- 单学期文档上限 60KB。
- 本地缓存按学号 + 学期隔离；联网写失败标记 dirty，下次登录优先补传。
- 旧版全局 `custom_courses` 不自动跨账号迁移，首次迁移需要用户确认。

## ICS 导出

- 入口：“我的 → 课表 → 导出到日历”。
- 可分别选择教务/自定义课程、收藏蹭课和考试。
- 按第一周日期逐周展开，支持单双周和不连续周次。
- 固定 `Asia/Shanghai`，使用稳定 UID，重复导入时可以覆盖旧事件。
- 提醒支持不提醒、提前 10、15、30 分钟。
- 缺少第一周日期时拒绝导出。
- 分享失败且非用户取消时，回退为复制 ICS 文本。

## 验证

- `go test ./...`
- `go vet ./...`
- `node tools/test_course_selection.js`
- `node tools/test_schedule_customization.js`
- `node tools/test_ics.js`
- `node tools/test_freeclass.js`
- `node tools/test_schedule_query.js`
- `node tools/test_api_smoke.js`
- `python tools/verify_miniapp.py .`
- `python tools/verify_privacy.py .`
