# 前后端 API 文档

> 状态：现行
>
> 最后核对：2026-12-08

## 文档入口

- [前后端接口契约](frontend-backend-contract.md)：完整路由、鉴权和前端调用映射。
- [API 错误响应规范](../product/api-error-standard-2026-12-01.md)：稳定错误码、状态码和日志约定。
- [当前架构](../architecture/current.md)：认证、会话、数据库和部署边界。

## 调用方式

小程序生产环境优先使用 `wx.cloud.callContainer()`：

```js
wx.cloud.callContainer({
  config: { env: 'prod-d1g32cv4n1430dfb6' },
  path: '/api/status',
  method: 'GET',
  header: {
    'X-WX-SERVICE': 'flask-5da7',
    'X-Auth-Token': token
  }
})
```

本地调试使用 `http://127.0.0.1:5000`，由 `utils/config.js` 的 `USE_LOCAL` 和
`LOCAL_BASE` 控制。生产备用 HTTPS 基址仅供开发期 `wx.request` 使用。

## 鉴权

| 鉴权级别 | 请求凭证 | 说明 |
|---|---|---|
| 公开 | 无 | 健康检查、静态资源、公开内容、校园服务与资料库 |
| 学生会话 | `X-Auth-Token` | 登录、课表、成绩、教务和校园工具接口 |
| 设备恢复 | `student_id` + `recovery_token` | 仅用于 `/api/resume-session` 恢复失效会话 |
| 删除凭证 | `X-Credential-Delete-Token` | 仅删除服务端保存的加密密码 |
| 管理员 | `X-Admin-Token` | `/api/admin/*` 管理接口 |

`X-WX-OPENID` 只有在请求经过微信云托管网关时才可信。服务不得绕过该网关直接暴露，
后端会校验其长度和字符范围。

## 通用参数

- `semester`：支持 `2026-2027-1`、`2026-2027-2`、`2026-2027秋学期` 等格式；后端统一为
  `YYYY-YYYY-N`。
- `page`：从 1 开始。
- `page_size`：各接口有独立上限，超出时被限制到安全范围。
- 多选标签使用 JSON 字符串数组，例如
  `colleges=["计算机科学与工程学院","自动化学院"]`。

## 响应约定

成功响应至少包含 `success: true`。错误响应统一为：

```json
{
  "success": false,
  "code": "JWC_SESSION_EXPIRED",
  "message": "教务会话已失效，请重新登录",
  "retryable": false,
  "rid": "请求编号"
}
```

- `rid` 与响应头 `X-Request-ID` 对应。
- 会话失效返回 401；参数错误返回 400；上游异常通常返回 502；超时返回 504。
- 前端不记录 Token、密码、Cookie、联系人参数或完整请求体。

## 维护规则

1. `internal/httpapi/server.go` 是后端路由清单的唯一来源。
2. `.miniapp/utils/api/*.js` 是前端调用函数的唯一来源。
3. 新增、删除或变更路由时必须同步更新
   [frontend-backend-contract.md](frontend-backend-contract.md)。
4. 运行 `python tools/check_api_docs.py` 校验路由和前端模块覆盖。
