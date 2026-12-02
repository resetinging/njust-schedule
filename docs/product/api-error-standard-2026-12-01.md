# API 错误响应规范（2026-12-01）

> 状态：现行；适用于教务、图书馆和公共上游请求。

## 响应结构

所有 JSON 错误响应至少包含：

```json
{
  "success": false,
  "code": "JWC_UPSTREAM_TIMEOUT",
  "message": "教务响应超时，请稍后重试",
  "retryable": true,
  "rid": "请求编号"
}
```

- `success`：始终为 `false`。
- `code`：稳定错误码，供前端判断和日志检索。
- `message`：可直接展示给用户的简短中文说明。
- `retryable`：是否适合由用户稍后重试。
- `rid`：与 `X-Request-ID` 和服务端详细日志对应。
- 响应头 `X-Error-Code` 与 JSON `code` 相同，供请求摘要日志记录。

## 状态码与错误码

| HTTP | code | 含义 |
|---|---|---|
| 400 | `INVALID_REQUEST` | 参数、表单或请求体无效 |
| 401 | `UNAUTHORIZED` | 未登录或会话无效 |
| 401 | `JWC_SESSION_EXPIRED` | 教务会话失效 |
| 401 | `JWC_CAPTCHA_REQUIRED` | 需要验证码 |
| 401 | `JWC_LOGIN_FAILED` | 智慧理工账号、密码或账号状态校验失败 |
| 403 | `FORBIDDEN` | 无权限 |
| 404 | `NOT_FOUND` | 资源不存在或目标版本尚未部署 |
| 409 | `CONFLICT` | 版本或并发冲突 |
| 429 | `RATE_LIMITED` | 用户操作过于频繁 |
| 500 | `DATA_STORE_ERROR` | 数据库读取或保存失败 |
| 500 | `INTERNAL_ERROR` | 未分类的服务端错误 |
| 502 | `JWC_BAD_RESPONSE` | 教务页面或 JSON 结构异常 |
| 502 | `JWC_LOGIN_PAGE_UNAVAILABLE` | 智慧理工登录页临时异常或缺少预期表单，可稍后重试 |
| 502 | `JWC_UPSTREAM_ERROR` | 教务上游异常 |
| 502 | `JWC_UPSTREAM_HTTP` | 教务返回非预期 HTTP 状态 |
| 502 | `JWC_UPSTREAM_NETWORK` | 无法连接教务 |
| 502 | `LIBRARY_UPSTREAM_ERROR` | 图书馆上游异常 |
| 503 | `SERVICE_UNAVAILABLE` | 服务未配置或暂时不可用 |
| 503 | `JWC_BUSY` | 教务请求并发繁忙 |
| 504 | `JWC_UPSTREAM_TIMEOUT` | 访问教务超时 |
| 499 | `CLIENT_CANCELLED` | 客户端主动断开 |

## 分类顺序

1. 会话失效和验证码。
2. 请求期限和客户端取消。
3. 明确的上游 HTTP 状态。
4. MySQL 数据访问错误。
5. 明确的教务响应格式错误。
6. DNS、TLS、连接被拒绝等网络错误。
7. 无法分类时返回 `JWC_UPSTREAM_ERROR`。

## 日志

详细日志记录 `rid`、脱敏学号、操作名称、错误码、HTTP 状态、上游状态、可重试性和清洗后的底层错误。

- 不记录密码、Cookie、Token 或完整上游响应。
- URL 查询参数在日志中替换为 `<url>`。
- 底层错误最多保留 500 个字符。
- 5xx 使用 ERROR，4xx 使用 WARN，401 使用 INFO，客户端取消使用 DEBUG。
- 中间件仍保留一条请求级状态摘要；详细分类只记录一次。

## 考试刷新

- 教务 HTML 考试页有效但为空时，视为“0 场考试”，即使 JSON 补充接口失败也返回成功。
- 只有 HTML 和 JSON 都无法确认有效结果时才报错。
- 会话失效返回 401，超时返回 504，数据库失败返回 500，页面改版返回 502。

## 兼容性

- 旧前端只读取 `success` 和 `message`，新增字段不影响旧客户端。
- 新前端可在 5xx 提示中展示 `rid`，便于用户反馈。

## 小程序请求层

- HTTP 错误、网络失败、请求超时和 HTTP 200 但 `success=false` 都归一化为同一错误对象。
- 统一保留 `status_code`、`code`、`message`、`retryable` 和 `rid`。
- 5xx 消息自动附加请求编号，用户截图即可对应服务端日志。
- 客户端错误日志只记录方法、路径、状态、错误码、请求编号和消息，不记录参数、Token、密码或联系人信息。
- 401 自动重登逻辑保持不变；自动重登成功后不把中间 401 暴露为最终业务错误。
