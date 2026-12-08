# BOM 配置化改造回滚与备份说明

> 版本：v1.0
> 适用计划：`BOM配置化改造计划.md` v1.4
> 原则：新增表和新增字段均为向后兼容设计，不直接删除旧 BOM、订单快照或库存流水。

## 1. 上线前备份

在数据库服务器执行备份，保留完整结构、数据和触发器：

```bash
mysqldump -h 127.0.0.1 -u root -p \
  --single-transaction --routines --triggers \
  order_system > order_system_before_bom_upgrade.sql
```

要求：

- 备份文件不要放在系统临时目录。
- 记录备份时间和文件校验值。
- 在测试库恢复一次，确认备份可用。
- 上线前停止新订单和生产入库操作，避免迁移期间产生并发写入。

## 2. 应用启动迁移

新版本首次启动时会自动执行：

- 新增产品系列、墨水系列、颜色映射表。
- 新增订单明细 BOM 快照表。
- 新增生产 BOM 实际领料表。
- 新增产品系列版本和订单 BOM 版本表。
- 为已有产品系列和已有订单 BOM 快照回填初始版本。

迁移只新增结构，不删除旧数据。

## 3. 上线检查 SQL

```sql
SELECT COUNT(*) FROM product_series;
SELECT COUNT(*) FROM ink_series;
SELECT COUNT(*) FROM order_item_bom_snapshot;
SELECT COUNT(*) FROM product_series_versions;
SELECT COUNT(*) FROM order_item_bom_versions;
SELECT * FROM schema_migrations ORDER BY applied_at DESC;
```

重点检查：

- 旧产品、旧订单、旧库存流水数量未减少。
- 新订单可以正常创建 BOM 快照。
- 生产入库可以读取订单 BOM 快照。
- 产品系列和墨水系列页面可以编辑、停用。
- 未使用记录可以删除，已使用记录只能停用。

## 4. 应用回滚

如果新版本出现严重问题：

1. 停止新版本服务。
2. 恢复旧版本可执行文件和页面模板。
3. 不要立即删除新增表，先保留数据。
4. 使用旧版本启动，旧版本会忽略新增表。
5. 对旧版本进行订单、库存、生产冒烟测试。

## 5. 数据库回滚

只有在确认新增数据不再需要时，才执行结构回滚。

推荐先导出新增表：

```bash
mysqldump -h 127.0.0.1 -u root -p order_system \
  product_series product_series_colors ink_series ink_series_colors \
  product_series_ink_series product_series_bom_items \
  order_item_bom_snapshot production_bom_usage \
  product_series_versions order_item_bom_versions \
  bom_change_logs > bom_new_tables_archive.sql
```

结构回滚原则：

- 不删除 `products`、`raw_materials`、`orders`、`order_items` 的原始数据。
- 新增字段可以保留，旧版本代码不影响其存在。
- 新增表可以保留，不必为了回滚立即删除。
- 只有确认回滚窗口结束、备份完整且业务确认后才考虑删除新增表。

## 6. 出错后的业务恢复建议

### 产品系列建错

- 未被订单、库存、BOM 流水引用：编辑或安全删除。
- 已被引用：停用错误系列，新建正确系列，再调整产品系列默认墨水映射。

### 墨水系列建错

- 未被产品系列或订单引用：编辑或安全删除。
- 已被引用：停用错误系列，新建正确系列，使用批量替换更新默认映射。
- 历史订单 BOM 快照保持不变。

### 订单 BOM 改错

- 已提交订单可以通过 BOM 版本历史查看变更记录。
- 如订单尚未开始生产，可通过订单 BOM 变更再次生成新版本。
- 已开始生产或已发货订单不直接修改历史 BOM。

## 7. 回滚验收清单

- [ ] 数据库备份文件存在且可恢复。
- [ ] 旧版本应用可以连接升级后的数据库。
- [ ] 旧订单可以正常查看。
- [ ] 旧库存流水和成本不被修改。
- [ ] 新版本订单 BOM 快照未被旧版本覆盖。
- [ ] 回滚后生产入库和成品出库可用。
- [ ] 回滚原因、时间和操作人已记录。
