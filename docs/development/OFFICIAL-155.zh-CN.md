# Kessoku 稳定线与官方客户端兼容记录

[English](OFFICIAL-155.md) · 2026-12-13 · v3.0.7 `94a72df7` → `884f99e0` → `c80bb0a5` → `05f0a383`

## WebClient 的两种断开

[问题 #18](https://github.com/q1ngyang/rustdesk-api-kessoku/issues/18) 确实存在。[PR #19](https://github.com/q1ngyang/rustdesk-api-kessoku/pull/19) 已按其原目标合入 master，合并提交为 `09177d93`。master 当时在 v3.0.8，两个标签的 web-client 目录相同。稳定分支只从这次 PR 取回 `6e233dce` 的修复，未合入预览分支。

| 条件 | 原版和修复结果 |
| --- | --- |
| 已通过校验的空明文 | 用真实接收逻辑及成对 SecretChannel 连发两次空消息，再发 TestDelay。v3.0.7 报 `Unsupported application message field(s): none`。#19 先打开密封帧并推进接收计数，再跳过空明文。后续消息正常，空密文和未知非空消息仍会报错。 |
| 1.5.5 被控端关闭音频、剪贴板、文件传输 | 原版与仅有 #19 的代码都报 `Expected LoginResponse`。桌面会在回登录结果前发送权限通知。维护分支按 [协议说明](WEB-CLIENT-WIRE-SPEC.md) 处理通知，仍等登录成功才开始显示桌面。浏览器解码 1280×900 VP9，点击后[受控端显示 789](web-client-155/web-restricted.png)。 |
| 再关闭键鼠 | 可以看画面，同样的操作下[计算器保持 0](web-client-155/web-view-only.png)。权限通知不会开启音频、剪贴板或文件服务。 |
| 默认通道设置 | 1.5.5 在本次短连接中原版与 #19 都收到了视频。另用 1.4.9 验证原版、#19 和维护分支，均收到视频。空帧错误在受控接收测试中重现，真实桌面没有稳定触发，报告者列出的 1.4.4、1.4.8、1.5.0 未逐版复测。 |

实测使用 Chrome for Testing 151、各版 RemoteClient、隔离的 Starry 1.3.0 与 Linux X11 桌面。使用单独的组件页面、测试配置和实验密码，未连生产账户。范围包括 WSS、桌面认证、视频及鼠标。完整 Kessoku 登录、管理台跳转、打包安装、跨平台和长稳尚未验收。旧安装中的静态包不会因 PR 合并自动更新，需要重新构建并部署。

## 维护分支的后端变化

* 按[官方上报与重试行为](https://github.com/rustdesk/rustdesk/blob/c8fcee54fa301850cbe22190e0c2dc38ba4f67bf/src/server/connection.rs#L1642-L1826)，连接、文件上报带 nonce 时，将回执和效果放在同一事务，提交后返回空 200。五分钟内同类同设备同 nonce 相同正文只生效一次，正文不同返回 409。旧请求保留原 JSON 应答。原生无符号 64 位会话编号按十进制准确保存。
* 空提供方返回 `common-oidc/[]`。群组分页兼容 current 和 page，非零 page 优先。固定排序，按当前页的设备组 ID 查名称。保留用户已有的可见范围。
* 传统心跳窗口默认 60 秒。`rustdesk.legacy-online-timeout-seconds` 可设 0 或 60 至 360。仅当现场特意把空闲间隔设为 300 秒时，可评估 345 秒并接受离线感知延迟。用过 Presence V2 的设备不延长租约。
* 已有加密双因素数据而缺失原密钥时，初始化停止。恢复同一份备份中的密钥后再启动。

## 数据迁移与回退

本地开发库号 **322** 预留给新增的 `native_audit_receipts`。主库 314 至 321 属于另一条开发链，本分支拒绝迁移。正式版本与渠道尚未确定，不能仅凭沿用的 3.0.7 版本字段识别程序。

1. 停止写入，一起备份数据库、配置、数据卷及匹配的密钥。先在副本运行新程序的 `database status -c config.yaml --json`，确认原库 313。
2. 运行 `database migrate -c config.yaml --json`，再查状态。真实 SQLite 副本由 313 升为 322，第二次迁移返回 `migrated=false`，原会话编号 18446744073709551615 和数据库完整性均保留。
3. 回退需停止新程序，另存现状，恢复同一时间点的 313 数据和密钥，再用原 v3.0.7 查状态。原程序对 322 返回 `newer_than_binary`、`safe_to_start=false`。恢复后回到 current，原记录与完整性检查通过。备份后新增的记录需另行对账。MySQL、PostgreSQL 实库和生产恢复尚未验证。

本地通过 Go 全量测试（20 个包）、5 个包的 race 检查、WebClient 67 项测试与生产构建、Swag v1.16.6 文档复核。[合并后的远端 CI](https://github.com/q1ngyang/rustdesk-api-kessoku/actions/runs/49011345696) 中，文档、Go 测试与 race 通过，管理前端依赖检查及 Go 扫描步骤失败。该工作流针对 master，未验证本地维护提交。
