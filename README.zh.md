# 飞书开放接口 SDK

Agent v1 完整调用示例（对话、SSE、文件上传、续读与打断）：[接入指南](./sample/agent/README.md)。

[English](./README.md) | [简体中文](./README.zh.md)

飞书开放平台提供了一系列服务端原子 API，用于实现多种业务能力。但在实际编码中，开发者通常还需要处理 access token 获取与维护、数据加解密、请求签名校验等通用逻辑；同时，缺少语义化调用方式和类型系统支持也会增加编码负担。

为了解决这些问题，飞书开放平台提供了开放接口 SDK。SDK 封装了冗长的通用逻辑，提供完善的类型系统和语义化编程接口，帮助开发者提升编码体验。

## 环境要求

- Go 1.17 或更高版本

## 介绍文档

- [开发前准备（安装 SDK）](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/server-side-sdk/golang-sdk-guide/preparations)
- [调用服务端 API](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/server-side-sdk/golang-sdk-guide/calling-server-side-apis)
- [处理事件订阅](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/server-side-sdk/golang-sdk-guide/handle-events)
- [处理卡片回调](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/server-side-sdk/golang-sdk-guide/handle-callback)
- [常见问题](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/server-side-sdk/faq)
- [商店应用 ClientAssertion 认证](./doc/isv-client-assertion.md)

## 高级封装 Channel 模块

SDK 提供了一个基于 WebSocket 和 API Client 封装的 Channel 模块。它将飞书机器人接入过程中的事件监听、消息归一化、发送流式回复、上传媒体等操作进行了高层封装，让开发者能更专注业务逻辑。

- [Channel 模块文档（中文）](./doc/channel.zh.md)
- [Channel Module Documentation (English)](./doc/channel.md)

## 一键创建应用

SDK 提供了 `registration.RegisterApp` 方法，基于 OAuth 2.0 Device Authorization Grant（RFC 8628）协议实现一键创建应用。调用后会返回一个验证链接，用户在飞书/Lark 中打开链接或扫码完成授权后，即可自动注册应用并获取 `App ID` 与 `App Secret`，无需手动前往开发者后台创建。

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	"github.com/larksuite/oapi-sdk-go/v3/scene/registration"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := registration.RegisterApp(ctx, &registration.Options{
		OnQRCode: func(info *registration.QRCodeInfo) {
			fmt.Printf("open or scan this url: %s\n", info.URL)
			fmt.Printf("the link expires in %d seconds\n", info.ExpireIn)
		},
		OnStatusChange: func(info *registration.StatusChangeInfo) {
			// status: polling | slow_down | domain_switched
			fmt.Printf("registration status: %s", info.Status)
			if info.Interval > 0 {
				fmt.Printf(", next poll after %d seconds", info.Interval)
			}
			fmt.Println()
		},
	})
	if err != nil {
		var regErr *registration.RegisterAppError
		if errors.As(err, &regErr) {
			fmt.Printf("register app failed: code=%s, description=%s\n", regErr.Code, regErr.Description)
			return
		}
		panic(err)
	}

	fmt.Println("App ID:", result.ClientID)
	fmt.Println("App Secret:", result.ClientSecret)

	client := lark.NewClient(result.ClientID, result.ClientSecret)
	_ = client
}
```

### 自定义权限、事件、回调与更新已有应用

创建应用时，可通过 `Options.Addons` 在平台基础模板上增量申请权限、事件订阅和回调。这些配置会预填到用户扫码后的确认页中，用户确认后生效。`Options.CreateOnly=true` 时，页面只允许创建新应用；传入 `Options.AppID` 时，页面会进入更新已有应用配置的确认流程。

```go
_, err := registration.RegisterApp(ctx, &registration.Options{
	Addons: &registration.AppAddons{
		Scopes: registration.AppAddonsScopes{
			Tenant: []string{"im:message:send_as_bot"},
			User:   []string{"calendar:calendar:read"},
		},
		Events: registration.AppAddonsEvents{
			Items: registration.AppAddonsEventItems{
				Tenant: []string{"im.message.receive_v1"},
			},
		},
		Callbacks: registration.AppAddonsCallbacks{
			Items: []string{"card.action.trigger"},
		},
	},
	CreateOnly: true,
	OnQRCode: func(info *registration.QRCodeInfo) {
		fmt.Println(info.URL)
	},
})
if err != nil {
	panic(err)
}

_, err = registration.RegisterApp(ctx, &registration.Options{
	AppID: "cli_xxx",
	Addons: &registration.AppAddons{
		Scopes: registration.AppAddonsScopes{
			Tenant: []string{"drive:drive.metadata:readonly"},
		},
	},
	OnQRCode: func(info *registration.QRCodeInfo) {
		fmt.Println(info.URL)
	},
})
if err != nil {
	panic(err)
}
```

注意：`Addons` 仅支持增量叠加，不支持删除基础模板中的配置；SDK 只校验数据形状和非空字符串，不校验权限点、事件或回调名称是否存在。

#### 通过 `Preset` 选择模板底座

`AppAddons.Preset` 用于选择应用创建的模板底座（与 `Options.AppPreset` 无关，后者只预填应用名称、描述和头像）：

| 取值 | 模板底座 | 行为 |
| ---- | ---- | ---- |
| 不设置（`nil`） | 平台默认模板 | 与该字段出现之前完全一致；编码后的 payload 不含 `preset` 键。 |
| `false` | 最小基础模板 | 确认页只展示 `Addons` 中显式声明的权限、事件和回调。 |
| `true` | 平台默认模板 | 显式声明使用默认底座，效果与不设置相同。 |

`Preset` 为 `false` 时，允许 `Addons` 不携带任何权限、事件或回调——页面仍会进入确认流程，创建仅含最小底座能力的应用：

```go
preset := false
_, err := registration.RegisterApp(ctx, &registration.Options{
	Addons: &registration.AppAddons{
		Preset: &preset,
	},
	OnQRCode: func(info *registration.QRCodeInfo) {
		fmt.Println(info.URL)
	},
})
if err != nil {
	panic(err)
}
```

### `registration.RegisterApp` 参数

| 参数 | 描述 | 类型 | 必填 | 默认值 |
| ---- | ---- | ---- | ---- | ---- |
| `ctx` | 控制注册流程的超时与取消；取消 `context` 会终止轮询。 | `context.Context` | 是 | - |
| `Options.Source` | 来源标识，会拼入二维码 URL 的 `source` 参数，格式为 `go-sdk/{source}`。 | `string` | 否 | `go-sdk` |
| `Options.Domain` | 自定义飞书认证域名，支持传完整前缀，如 `https://accounts.feishu.cn`。 | `string` | 否 | `https://accounts.feishu.cn` |
| `Options.LarkDomain` | 自定义 Lark 认证域名；检测到 `tenant_brand=lark` 时自动切换。 | `string` | 否 | `https://accounts.larksuite.com` |
| `Options.AppPreset` | 预设应用信息，仅用于初始化创建页；用户仍可在页面修改，最终以页面提交为准。 | `*registration.AppPreset` | 否 | - |
| `Options.AppPreset.Avatar` | 应用头像 URL，支持 1-6 个；第一个默认选中。传原始 URL，SDK 会编码。头像展示、图片可访问性、GIF 取帧等由创建页处理。 | `[]string` | 否 | - |
| `Options.AppPreset.Name` | 应用名称，支持 `{user}` 占位符；传原始值，SDK 会编码。 | `string` | 否 | - |
| `Options.AppPreset.Desc` | 应用描述，支持 `{user}` 占位符；传原始值，SDK 会编码。 | `string` | 否 | - |
| `Options.Addons` | 增量权限、事件、回调配置，预填到扫码后的确认页，用户确认后生效。 | `*registration.AppAddons` | 否 | - |
| `Options.Addons.Preset` | 模板底座选择：不设置为平台默认模板；`false` 为最小基础模板（此时允许增量为空）；`true` 为显式声明默认底座。 | `*bool` | 否 | - |
| `Options.Addons.Scopes.Tenant` | 应用身份权限列表，如 `im:message:send_as_bot`。 | `[]string` | 否 | - |
| `Options.Addons.Scopes.User` | 用户身份权限列表，如 `calendar:calendar:read`。 | `[]string` | 否 | - |
| `Options.Addons.Events.Items.Tenant` | 应用身份事件列表，如 `im.message.receive_v1`。 | `[]string` | 否 | - |
| `Options.Addons.Events.Items.User` | 用户身份事件列表，如 `calendar.calendar.event.changed_v4`。 | `[]string` | 否 | - |
| `Options.Addons.Callbacks.Items` | 回调列表，如 `card.action.trigger`。 | `[]string` | 否 | - |
| `Options.CreateOnly` | 为 `true` 时落地页仅允许创建新应用；与 `Options.AppID` 同时传入时，页面侧优先走新建流程。 | `bool` | 否 | `false` |
| `Options.AppID` | 已有应用的 App ID；传入后会作为二维码 URL 的 `clientID` 参数，用于更新已有应用配置。 | `string` | 否 | - |
| `Options.OnQRCode` | 验证链接就绪时的回调，参数为 `{ URL, ExpireIn }`。可直接展示链接，或将其渲染为二维码供用户扫码。 | `func(info *registration.QRCodeInfo)` | 是 | - |
| `Options.OnStatusChange` | 轮询状态变化回调，参数为 `{ Status, Interval }`。`Status` 可能为 `polling`、`slow_down`、`domain_switched`。 | `func(info *registration.StatusChangeInfo)` | 否 | - |

### 返回值

| 字段 | 类型 | 描述 |
| ---- | ---- | ---- |
| `ClientID` | `string` | 应用的 `App ID` |
| `ClientSecret` | `string` | 应用的 `App Secret` |
| `UserInfo` | `*registration.UserInfo` | 扫码用户信息 |
| `UserInfo.OpenID` | `string` | 扫码用户的 `open_id` |
| `UserInfo.TenantBrand` | `string` | `"feishu"` 或 `"lark"` |

### 错误处理

返回的错误通常可以通过 `errors.As(err, &registration.RegisterAppError)` 获取 `Code` 与 `Description` 字段。更具体的错误类型还包括 `registration.AccessDeniedError` 和 `registration.ExpiredError`。

| `Code` | 描述 |
| ---- | ---- |
| `access_denied` | 用户拒绝授权 |
| `expired_token` | 二维码过期或轮询超时 |
| `invalid_response` | 接口返回缺少必要字段或响应为空 |

## 扩展示例

我们还基于 SDK 封装了常用的 API 组合调用及业务场景示例，如：

* 消息
    * [发送文件消息](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/composite_api/im/send_file.go)
    * [发送图片消息](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/composite_api/im/send_image.go)
* 通讯录
    * [获取部门下所有用户列表](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/composite_api/contact/list_user_by_department.go)
* 多维表格
    * [创建多维表格同时添加数据表](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/composite_api/base/create_app_and_tables.go)
* 电子表格
    * [复制粘贴某个范围的单元格数据](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/composite_api/sheets/copy_and_paste_by_range.go)
    * [下载指定范围单元格的所有素材列表](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/composite_api/sheets/download_media_by_range.go)
* 教程
    * [机器人自动拉群报警](https://github.com/larksuite/oapi-sdk-go-demo/blob/main/quick_start/robot)（[开发教程](https://open.feishu.cn/document/home/message-development-tutorial/introduction)）

更多示例可参考：https://github.com/larksuite/oapi-sdk-go-demo

## 加入交流互助群

[单击加入交流互助](https://applink.feishu.cn/client/chat/chatter/add_by_link?link_token=985nb30c-787a-4fbb-904d-2cf945534078)

## License

MIT

## Webhook 来源校验

未配置 EncryptKey 且显式配置非空 VerificationToken 时，SDK 会在分发普通事件和回调前严格校验 token：v1 使用顶层 `token`，v2 使用 `header.token`；缺失、null、空字符串、非字符串或不匹配均拒绝。显式配置 VerificationToken 后，challenge 请求同样必须通过校验。

两个凭证都为空时保留原有行为。加密事件继续使用现有解密和签名校验；长连接继续通过内部可信分发路径处理。

回滚：撤销本次修复会恢复已配置 VerificationToken 却未严格校验的缺口；回滚前应确保 Webhook 入口已有独立来源校验。

### 运行中更新 Webhook 凭证

初始化时注册一个成组的 Provider，即可在运行中更新凭证，无需重新创建 dispatcher。建议将从配置系统或 KMS 获取的凭证缓存在本地 `sync/atomic.Value` 中：

```go
var currentCredentials atomic.Value
currentCredentials.Store(initialCredentials) // 启动时加载的 dispatcher.WebhookCredentials

eventDispatcher := dispatcher.NewEventDispatcher("", "").
    WithWebhookCredentialsProvider(func(ctx context.Context) (dispatcher.WebhookCredentials, error) {
        if err := ctx.Err(); err != nil {
            return dispatcher.WebhookCredentials{}, err
        }
        return currentCredentials.Load().(dispatcher.WebhookCredentials), nil
    })

// 配置监听器获取完整的新 EncryptKey / VerificationToken 后：
currentCredentials.Store(updatedCredentials) // 必须同为 WebhookCredentials 类型
```

示例使用 `context`、`sync/atomic` 和 `github.com/larksuite/oapi-sdk-go/v3/event/dispatcher`。接收请求前初始化缓存，更新时原子替换包含 EncryptKey 和 VerificationToken 的完整结构体，禁止记录凭证日志。

注册时不调用 Provider。`Handle` 每次处理普通事件、卡片回调或 challenge 请求时，在解析和解密前调用一次，后续所有步骤使用同一个请求快照。在途请求继续使用已读取的快照，后续请求读取新配置。可信长连接 `Do` 分发不调用 Provider。未注册 Provider（或注册 nil）时使用构造参数。

Provider 成功返回两个空字符串时保留静态空配置的历史行为，包括 challenge 原有的 token 比较。Provider 返回错误、发生 panic 或请求已取消时拒绝请求，不进入 handler、不回退到静态凭证，响应和日志不包含原始错误或 panic 内容。Provider 必须线程安全，建议快速读取本地缓存；如需外部 I/O，必须响应请求 context 并自行设置超时。SDK 不增加重试或后台任务，无法强制中断忽略取消信号的 Provider。

`WithWebhookCredentialsProvider` 与 handler 注册一样，仅在初始化阶段调用，不可在处理请求时并发修改 Provider 或 dispatcher 配置。回滚时移除 Provider 注册并恢复静态构造参数，保留 token 校验修复。灰度接入时观察 Provider 失败次数、耗时及 Webhook 错误率，避免敏感信息和高基数标签。

## WebSocket 连接 Host 与握手 Header

`domain` 用于 HTTP 获取连接地址。新增的连接 Host 只改写 WebSocket URL 的 `host[:port]`，保留协议、路径和查询参数；默认 DNS、TLS/SNI 跟随最终域名，已有自定义传输配置仍然生效。以下域名仅为占位示例。

```go
cli := larkws.NewClient(os.Getenv("APP_ID"), os.Getenv("APP_SECRET"),
    larkws.WithDomain("https://bootstrap.example.com"),
    larkws.WithConnectionHost("websocket.example.com:443"),
    larkws.WithConnectionHeaders(http.Header{"X-Route": []string{"events"}}),
    larkws.WithEventHandler(eventHandler),
)
```

握手 Header 在初始化时复制，每次连接再使用独立副本，首次连接和重连均生效，不发送到 HTTP 获取连接地址的请求。未配置时保留原行为。Host、Connection、Upgrade、Sec-WebSocket-* 不允许通过 Header 覆盖。Host 只检查空值、协议/路径和查询参数；其他地址及 Header 配置直接传入底层库，不增加 SDK 格式校验。上述基础 Host 和保留 Header 检查在网络调用前执行（Go 在 Start 返回错误，其他语言在构造或 build 时抛错）。只使用开发者可信配置，不直接透传终端请求中的 Host/Header。

## 使用 Tenant Access Token 建立长连接

`ws.WithTenantAccessTokenProvider` 支持使用外部提供的 TAT 申请建连地址。AppID 必填，AppSecret 可留空。

```go
type tenantAccessTokenProvider struct{}

func (p *tenantAccessTokenProvider) RetrieveToken(ctx context.Context) (string, error) {
    return os.Getenv("TENANT_ACCESS_TOKEN"), nil
}

client := larkws.NewClient(appID, "",
    larkws.WithTenantAccessTokenProvider(&tenantAccessTokenProvider{}),
    larkws.WithEventHandler(eventHandler),
)
err := client.Start(ctx)
```

Provider 返回不带 `Bearer ` 前缀的当前 TAT，负责缓存和刷新。SDK 在每次申请地址时调用 Provider，包括断线重连；环境变量仅用于演示接入方式，完整示例见 `sample/ws/sample.go` 的 `startWithTenantAccessToken`。

目标环境需要提供 `POST /callback/ws/v2/endpoint` 并安装 TAT 鉴权。SDK 发送 `Authorization: Bearer <TAT>` 和空 JSON `{}`，应用身份由 TAT 决定，不发送构造参数中的 appID、AppSecret 或 Client Assertion。`WithDomain`、`WithHttpClient` 和路由 Header 继续生效；Authorization 由 Provider 覆盖。

TAT Provider 不能与 Client Assertion Provider 同时配置。Provider 为 nil 时沿用原认证方式；TAT 失败不回退到其他凭证。HTTP 响应、业务错误及重连均沿用原有处理和配置，不增加 TAT 专属的 HTTP 错误分类或重试上限。
