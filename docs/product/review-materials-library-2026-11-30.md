# 复习资料库（2026-11-30）

> 状态：现行，v1.12.0 本地实现，尚未部署/发布。

## 数据模型

- `campus_materials`：资料主数据，包含名称、说明、价格分、启用状态和排序。
- `campus_material_tags`：资料标签，`tag_type` 为 `college` 或 `major`。
- 一份资料可以有多个学院标签和专业标签；同一份资料只保存一条价格。
- 共享联系方式保存在 `settings.campus_material_contact_v1`，微信号和 QQ 号可同时填写。

## 公开查询

- `GET /api/campus-materials?q=&colleges=&majors=&page=&page_size=`
- `q` 按资料名称包含匹配。
- `colleges` / `majors` 使用 JSON 字符串数组；同类型多选为 OR，学院与专业条件之间为 AND。
- `GET /api/campus-materials/meta` 返回启用资料的学院/专业标签计数和联系方式。
- `GET /api/campus-materials/:id` 返回单份资料详情。

## 管理后台

- 独立“复习资料”标签页，不与校园服务表单混排。
- 支持新增、修改、删除、启停、排序和按名称搜索。
- 学院标签和专业标签使用逗号分隔，保存时去重。
- 价格在后台按元输入，接口按分保存，避免浮点误差。
- 微信号和 QQ 号可同时配置，至少填写一项才能保存联系方式。

## 小程序

- 进入“期末复习”后使用资料检索界面，而不是旧校园服务列表。
- 名称搜索 280ms 防抖；学院/专业标签支持多选。
- 结果列表显示资料名、学院/专业标签和价格。
- 详情展示资料说明、全部标签和已配置的微信/QQ 号，并支持分别复制。
- 不展示二维码，也不上传或保存二维码图片。

## 初始数据

安全迁移 `1004_campus_materials` 在资料表为空时初始化：

- 计算机学院 4 份
- 自动化学院 7 份
- 机械工程学院 10 份
- 电子工程与光电技术学院 5 份

专业标签未自动推断，由管理员在后台补充。

## 测试

- `go test ./internal/campus ./internal/migrate ./internal/store ./internal/httpapi`
- `node tools/test_campus_services.js`
- `node tools/test_api_smoke.js`
- `python tools/verify_miniapp.py .`
- `python tools/verify_privacy.py .`
