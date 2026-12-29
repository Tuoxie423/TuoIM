# TuoIM 即时通讯后端

TuoIM 用 Go 和 Gin 实现，支持好友管理、单聊和群聊。客户端通过 HTTP 发送文字和图片，通过 WebSocket 接收新消息。MySQL 保存用户和聊天记录，Redis 用于缓存好友关系、记录在线状态和暂存离线消息。

前端单独维护，代码见 [GitHub](https://github.com/Tuoxie423/TuoIM-Frontend) 或 [Gitee](https://gitee.com/tuoxie423/tuo-im-frontend)。

## 本地运行

本地开发建议使用 Go 1.26+、MySQL 8.0 和 Redis 5.0+。运行后端前，先启动 MySQL 和 Redis。

### 配置后端

第一次运行时，在后端根目录把 [`config.example.yml`](config.example.yml) 复制为 `config.yml`。已有配置可以直接沿用。

| 配置项 | 怎么填 |
|---|---|
| `mysql` | 填写地址、端口、数据库名、用户名和密码。启动时会自动建库和更新表结构，账号需要相应权限。 |
| `redis` | 填写地址、密码和数据库编号。本地默认地址为 `127.0.0.1:6379`。 |
| `jwt.accessSecret` | 把示例值换成自己的随机密钥。令牌有效期由 `jwt.accessExpire` 设置，示例值为 3600 秒。 |
| `port.server`、`port.webSocket` | HTTP 默认用 `8080`，WebSocket 默认用 `8081`。 |
| `log.output` | `stdout` 输出到终端，`file` 写入文件，`both` 同时输出到两处。示例日志路径是 `./log/app.log`。 |

`config.yml` 里有密码和密钥，已加入 `.gitignore`，请勿提交。

### 启动和检查

在后端根目录启动服务。

```sh
go run .
```

打开 [http://localhost:8080/api/index](http://localhost:8080/api/index)，看到下面的响应就说明 HTTP 服务已启动。

```json
{"code":0,"msg":"ok","data":{"message":"welcome!"}}
```

如果要调试网页，先装好 Node.js。在**前端仓库根目录**另开终端运行 `node serve.js`，再打开 [http://localhost:8000](http://localhost:8000)。如果改了后端端口，记得同步修改前端 `app.js` 顶部的连接地址。

## 功能说明

| 功能 | 说明 |
|---|---|
| 账号 | 用手机号注册和登录，支持修改昵称、性别和头像。密码用 bcrypt 哈希后保存。 |
| 好友 | 按完整手机号查找用户，发送或处理好友申请，查看未读申请数和好友在线状态。删除好友只影响自己的列表，历史消息会保留。 |
| 单聊 | 双方互为好友才能发消息。第一次打开会话或发消息时创建房间，之后沿用同一个房间。 |
| 群聊 | 群主和管理员可以加人、移除成员、修改群名和群头像。管理员只能移除普通成员，群主不能直接退群。 |
| 图片 | 上传时用表单字段 `file`，支持 JPG、JPEG、PNG、GIF、WebP，单张不超过 5 MB。图片保存在本地 `upload/`，拿到地址就能访问。 |

## 消息处理

```text
发送请求 → 校验权限 → 消息入队 → 返回消息和 ID
                        ↓
                    后台分发
                        ├─ 推送给接收方，离线时存入 Redis
                        └─ 批量写入 MySQL，失败后重试
```

**发送成功表示消息已进入队列。** 如果此时马上查历史记录，可能还看不到这条消息。客户端可以用消息 ID 去重。ID 由雪花算法生成，接口按字符串返回，前端也要按字符串处理，以免丢失精度。

### 推送和存储

| 环节 | 处理方式 |
|---|---|
| 实时推送 | 服务端会向接收方的所有可用连接推送消息。如果没有可用连接，就暂存在 Redis，等对方上线再补发。发送方的其他设备需要重新拉取历史记录。 |
| 批量写入 | 每攒够 100 条消息就写一次 MySQL。不满 100 条的部分，每隔 100 毫秒写一次。队列满时，新的发送请求会等待。 |
| 失败重试 | 写入失败的消息放进 Redis 的 `fail_msg`，每 5 秒重试一批。数据库连不上时跳过本轮。单条消息重试 10 次仍失败，或内容无法解析，会转到 `fail_msg:dead`，留给人工处理。 |

当前按单实例运行，消息队列和 WebSocket 连接都在本进程里。进程异常退出时，还没写入数据库的消息可能丢失。

### 历史消息

单聊和群聊都用 `room_id` 查询历史记录。第一次请求不传 `cursor`，默认返回最新的 20 条。可以用 `limit` 指定每页条数，上限是 100 条。

如果 `data.has_more` 为 `true`，把本页最后一条消息的 `id` 作为下一次请求的 `cursor`，就能继续往前查。

## HTTP 接口

### 公开接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/index` | 检查服务是否正常 |
| POST | `/api/register` | 注册账号 |
| POST | `/api/login` | 登录，返回用户信息和 token |

### 需要登录的接口

从登录响应的 `data.token` 取出令牌。调用下表中的接口时，在请求头中加上 `Authorization: Bearer <token>`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/users/info` | 当前用户信息 |
| PUT | `/api/users/info` | 更新资料（昵称/头像/性别） |
| GET | `/api/users/search` | 按手机号搜索用户 |
| POST | `/api/friend/apply` | 发起好友申请 |
| POST | `/api/friend/agree` | 同意申请 |
| POST | `/api/friend/reject` | 拒绝申请 |
| DELETE | `/api/friend/delete` | 删除好友 |
| GET | `/api/friend/applyList` | 申请列表 |
| GET | `/api/friend/list` | 好友列表（含在线状态） |
| GET | `/api/friend/unreadNum` | 未读申请数 |
| POST | `/api/chat/send` | 发单聊消息 |
| GET | `/api/chat/history` | 历史消息（游标分页） |
| POST | `/api/room/get_or_create` | 获取或创建单聊房间 |
| POST | `/api/group/create` | 建群 |
| POST | `/api/group/send` | 发群消息 |
| POST | `/api/group/add` | 加人 |
| POST | `/api/group/remove` | 踢人 |
| POST | `/api/group/quit` | 退群 |
| POST | `/api/group/update` | 更新群信息（群名/头像） |
| GET | `/api/group/members` | 群成员列表 |
| GET | `/api/group/list` | 我的群列表 |
| POST | `/api/file/upload` | 上传图片，返回 `data.url` |

## WebSocket

登录后把地址中的 `<token>` 换成登录接口返回的令牌。

```text
ws://localhost:8081/ws?token=<token>
```

令牌无效时返回 HTTP 401。配套前端每 30 秒发送一次 `{"type":"heartbeat"}`。服务端默认 60 秒收不到客户端消息就断开连接，超时时间由 `timeout.heartbeatTimeout` 控制，单位为秒。

每个连接用两个 goroutine 分别处理读和写。某个连接的写缓冲区满了，服务端会断开这个慢连接。同一账号的最后一个连接断开后，才会清除在线状态。

## 代码目录

| 位置 | 主要内容 |
|---|---|
| [main.go](main.go)、[initial/](initial/)、[config/](config/) | 启动服务、连接数据库、读取配置 |
| [router/](router/)、[middleware/](middleware/)、[api/](api/) | 路由、登录校验、跨域处理和请求参数 |
| [service/](service/) | 用户、好友、群聊和消息逻辑，消息队列在 [message_queue.go](service/message_queue.go) |
| [models/](models/)、[cache/](cache/) | MySQL 表结构和 Redis 读写 |
| [ws/](ws/) | WebSocket 连接、心跳和消息推送 |
| [logger/](logger/)、[utils/](utils/) | 异步日志、JWT、密码哈希、消息 ID 和接口响应 |

## 数据表

| 表 | 用途 |
|---|---|
| `user_basic` | 用户信息，手机号唯一 |
| `user_apply`、`user_friend` | 好友申请和好友关系。加好友后，双方各有一条记录 |
| `room`、`room_friend` | 会话和单聊双方。两个用户的 ID 排序后组成唯一的 `room_key`，避免重复建房 |
| `room_group`、`group_member` | 群资料、群成员和角色 |
| `message` | 按会话保存消息，用消息 ID 翻页 |

## 部署说明

本地调试时，HTTP 和 WebSocket 都允许任意来源访问。对外部署前，请在 [middleware/cors.go](middleware/cors.go) 和 [ws/connect.go](ws/connect.go) 中限制允许访问的来源。

如果需要多实例部署，可以把进程内队列换成独立的消息队列，再增加跨实例推送，让连接到不同服务器的用户也能实时收发消息。
