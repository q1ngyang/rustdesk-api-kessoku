# Kessoku v3.0.9

停止写入，整体备份 3.0.7 的库、配置、数据与密钥。在副本确认 313 后迁移至 322，新增 native_audit_receipts。314–321 与预览版须单独评估，禁止自动降级。回退须停写并保留 322 现场，恢复同组 313 备份和原程序，单独对账备份后写入。

## 独立部署验证

先停旧写入者，复制完整工作目录、数据库、证书、公钥、2FA 密钥与配置。SQLite 停写后连同 WAL 一起复制，外库使用一致性备份。隔离恢复并验证管理员、绑定、审计和设备数量。保留旧组件与读写策略。

```sh
./kessoku-api version --json
./kessoku-api config validate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
./kessoku-api database migrate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
```

空库返回 empty，313 为 upgrade_required，322 为 current，重复迁移 migrated=false。314–321 invalid 和 323 newer_than_binary 均退出 5。缺配置退出 3，连接失败退出 4。迁移只交给一个进程。升级顺序为 HBBR、HBBS 和对应 Agent、Kessoku。恢复顺序相反。不可让 3.0.7 读写 322。

遇到 v3.0.8 或 Starry 1.3.1 预览部署，先查程序来源、schema、特有配置和绑定。未验证扩展不自动导入。若保留加密 2FA 数据却缺密钥，从匹配备份恢复原密钥。仅在核实所有者并备份后按本地维护 CLI 对单个账户重设 2FA，无法解密的资料不自动恢复。
