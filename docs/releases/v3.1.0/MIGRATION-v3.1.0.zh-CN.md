# Kessoku v3.1.0

使用新[单机向导](../../../examples/guided/README.zh-CN.md)时，可从管理界面停写备份，在新主机用同一域名导入空目录。原 combined 模板的 SQLite 站点先停服并执行新版 setup export。下文适用于独立部署，不能将旧数据库裸文件当成向导备份导入。官方桌面客户端最低支持 1.5.5。

停止写入，整体备份 3.0.7 的库、配置、数据与密钥。在副本确认 313 后迁移至 327，新增原生审计回执、受管中继、双端路由策略、身份记录及计量表。314–321 与预览版须单独评估，禁止自动降级。回退须停写并保留 327 现场，恢复同组 313 备份和原程序，单独对账备份后写入。

## 独立部署验证

先停旧写入者，复制完整工作目录、数据库、证书、公钥、2FA 密钥与配置。SQLite 停写后连同 WAL 一起复制，外库使用一致性备份。隔离恢复并验证管理员、绑定、审计和设备数量。保留旧组件与读写策略。

```sh
./kessoku-api version --json
./kessoku-api config validate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
./kessoku-api database migrate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
```

空库返回 empty，313 为 upgrade_required，327 为 current，重复迁移 migrated=false。实验分支 314–321 返回 invalid，高于 327 的库返回 newer_than_binary。两种情况均退出 5。缺配置退出 3，连接失败退出 4。迁移只交给一个进程。升级顺序为 HBBR、HBBS 和对应 Agent、Kessoku。恢复顺序相反。不可让 3.0.7 读写 327。

遇到 v3.0.8 或 Starry 1.3.1 预览部署，先查程序来源、schema、特有配置和绑定。未验证扩展不自动导入。若保留加密 2FA 数据却缺密钥，从匹配备份恢复原密钥。仅在核实所有者并备份后按本地维护 CLI 对单个账户重设 2FA，无法解密的资料不自动恢复。

仅供旧内测组的 322 可在副本迁至 327。不得把已运行过中间开发快照的同号库当成全新库。正式部署须重新核验安装输入，恢复旧快照前隔离受管池，按当前撤销记录重新配对，避免旧快照恢复已撤销的身份。

内部 324 升至 325 时新增两列，分别保存团队公告和显示方式。旧配置默认沿用个人公告。回退先停写，再还原 324 快照和同版程序。

内部 325 升至 326 时，为每个中心增加受管 GEO v2 策略、上一版、草稿和确认状态。升级默认保留 Fleet v1。先备份中心和 Kessoku 的同一时点数据，验证支持 v2 后再手动切换。旧版无法写入已升级的中心，退回时先隔离受管准入，按最新撤销记录核对备份。


326 → 327 新增设备接入状态、连接发生时的账号归属和个人同步偏好。已有设备保留，旧连接仅保留在管理员审计中，避免依据现有绑定把历史记录分给新用户。设备接入控制另需 Starry 的 peer_access=1。
