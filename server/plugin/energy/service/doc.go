package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 单据公共服务：单据号生成、库存过账、库存查询。
//
// 这里的函数都必须能在事务里调用（第一个参数是 tx），
// 因为「审核单据 + 过账库存」必须原子完成，否则会出现单据已审核但库存没加的情况。

// NextDocCode 生成单据号：前缀 + yyyyMMdd + 3 位流水。
// 例：CGDD20261101001。
//
// 用「当天已有最大流水 + 1」而不是 count + 1：删过单据之后 count 会重复，
// 唯一索引虽然挡住了重复，但会报错，体验很差。
func NextDocCode(tx *gorm.DB, table, prefix string) (string, error) {
	return NextDocCodeAt(tx, table, prefix, time.Now())
}

// NextDocCodeAt 按指定业务日期生成单据号。
//
// 正常录入用 NextDocCode（今天）；模拟历史数据时传单据日期，
// 这样单据号和单据日期才对得上，不会出现「2025 年的单、2026 年的号」。
func NextDocCodeAt(tx *gorm.DB, table, prefix string, at time.Time) (string, error) {
	base := prefix + at.Format("20060102")
	var last string
	err := tx.Table(table).
		Select("code").
		Where("code LIKE ?", base+"%").
		Order("code desc").Limit(1).Scan(&last).Error
	if err != nil {
		return "", err
	}

	seq := 1
	if len(last) == len(base)+3 {
		var n int
		if _, e := fmt.Sscanf(last[len(base):], "%03d", &n); e == nil {
			seq = n + 1
		}
	}
	for i := 0; i < 200; i++ {
		code := fmt.Sprintf("%s%03d", base, seq+i)
		var exist int64
		if e := tx.Table(table).Where("code = ?", code).Count(&exist).Error; e != nil {
			return "", e
		}
		if exist == 0 {
			return code, nil
		}
	}
	return "", fmt.Errorf("单据号生成失败，请稍后重试")
}

// NextPlanCode 生成生产计划号：JH-年月-3 位流水，例 JH-202611-001。
//
// 月份取计划开始日，跨月排产时计划号和计划周期才对得上；
// 用「同月最大流水 + 1」而不是 count + 1，删过计划后不会撞唯一索引。
func NextPlanCode(tx *gorm.DB, at time.Time) (string, error) {
	base := "JH-" + at.Format("200601") + "-"
	var last string
	// Unscoped：软删除的计划仍占着 code 唯一索引，不能重复使用它的计划号
	if err := tx.Unscoped().Model(&model.MfgPlan{}).
		Select("code").
		Where("code LIKE ?", base+"%").
		Order("code desc").Limit(1).Scan(&last).Error; err != nil {
		return "", err
	}

	seq := 1
	if len(last) == len(base)+3 {
		var n int
		if _, e := fmt.Sscanf(last[len(base):], "%03d", &n); e == nil {
			seq = n + 1
		}
	}
	for i := 0; i < 200; i++ {
		code := fmt.Sprintf("%s%03d", base, seq+i)
		var exist int64
		if e := tx.Unscoped().Model(&model.MfgPlan{}).Where("code = ?", code).Count(&exist).Error; e != nil {
			return "", e
		}
		if exist == 0 {
			return code, nil
		}
	}
	return "", fmt.Errorf("计划号生成失败，请稍后重试")
}

// stockKey 库存台账的唯一键
type stockKey struct {
	MaterialID  uint
	WarehouseID uint
	LocationID  uint
	BatchNo     string
}

// stockMove 一次库存变动
type stockMove struct {
	MaterialID  uint
	WarehouseID uint
	LocationID  uint
	BatchNo     string
	Qty         float64 // 正数
	Unit        string
	Direction   string // model.StockIn / model.StockOut
	BizType     string
	SourceType  string
	SourceID    uint
	SourceCode  string
	Operator    string
	Price       float64 // 入库时用于更新移动平均价
	AuxAttr     string
}

// ApplyStock 执行库存变动并写流水。必须在事务内调用。
//
// 入库：台账数量增加，同时按移动平均法更新成本单价。
// 出库：台账数量减少，不足则报错——不允许负库存。
//
//	化工原料被生产领走时必须账上有货，否则成本会算歪。
func ApplyStock(tx *gorm.DB, m stockMove) error {
	if m.Qty < 0 {
		return fmt.Errorf("数量不能为负")
	}
	if m.Qty == 0 {
		return nil
	}

	var st model.Stock
	err := tx.Where("material_id = ? AND warehouse_id = ? AND location_id = ? AND batch_no = ?",
		m.MaterialID, m.WarehouseID, m.LocationID, m.BatchNo).First(&st).Error

	if err == gorm.ErrRecordNotFound {
		if m.Direction == model.StockOut {
			return fmt.Errorf("库存不足：物料(ID %d) 批号「%s」没有库存记录", m.MaterialID, m.BatchNo)
		}
		st = model.Stock{
			MaterialID: m.MaterialID, WarehouseID: m.WarehouseID,
			LocationID: m.LocationID, BatchNo: m.BatchNo,
			Qty: m.Qty, Unit: m.Unit, AvgCost: m.Price, AuxAttr: m.AuxAttr,
		}
		if err = tx.Create(&st).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		switch m.Direction {
		case model.StockIn:
			// 移动平均：新单价 = (旧金额 + 新金额) / (旧数量 + 新数量)
			newQty := st.Qty + m.Qty
			if newQty > 0 && m.Price > 0 {
				st.AvgCost = roundN((st.Qty*st.AvgCost+m.Qty*m.Price)/newQty, 4)
			}
			st.Qty = newQty
			if m.AuxAttr != "" {
				st.AuxAttr = m.AuxAttr
			}
		case model.StockOut:
			if st.Qty+1e-9 < m.Qty {
				return fmt.Errorf("库存不足：物料(ID %d) 批号「%s」现有 %.4f，需要 %.4f",
					m.MaterialID, m.BatchNo, st.Qty, m.Qty)
			}
			st.Qty = roundN(st.Qty-m.Qty, 4)
		default:
			return fmt.Errorf("未知的库存方向：%s", m.Direction)
		}
		if err = tx.Save(&st).Error; err != nil {
			return err
		}
	}

	return tx.Create(&model.StockLog{
		BizType: m.BizType, Direction: m.Direction,
		MaterialID: m.MaterialID, WarehouseID: m.WarehouseID, LocationID: m.LocationID,
		BatchNo: m.BatchNo, Qty: m.Qty, Unit: m.Unit,
		SourceType: m.SourceType, SourceID: m.SourceID, SourceCode: m.SourceCode,
		Operator: m.Operator,
	}).Error
}

// RevertStock 反冲库存（弃审时用）。
// 直接把方向反过来调 ApplyStock，避免再写一套减法逻辑。
func RevertStock(tx *gorm.DB, m stockMove) error {
	if m.Direction == model.StockIn {
		m.Direction = model.StockOut
	} else {
		m.Direction = model.StockIn
	}
	m.Price = 0 // 反冲不动平均价
	return ApplyStock(tx, m)
}

// StockQty 查某物料在某仓库的可用数量合计（不分批次）。
func StockQty(tx *gorm.DB, materialID uint) (float64, error) {
	var qty float64
	err := tx.Model(&model.Stock{}).
		Select("COALESCE(SUM(qty),0)").
		Where("material_id = ? AND qty > 0", materialID).
		Scan(&qty).Error
	return roundN(qty, 4), err
}

// CheckStockEnough 检查某物料库存够不够，不够就返回可读的提示。
// 用于投料、销售出库审核前的预检，让错误提示比「库存不足」具体。
func CheckStockEnough(tx *gorm.DB, materialID uint, need float64) error {
	var mat model.Material
	if err := tx.Select("id", "code", "name", "unit").First(&mat, materialID).Error; err != nil {
		return fmt.Errorf("物料不存在")
	}
	qty, err := StockQty(tx, materialID)
	if err != nil {
		return err
	}
	if qty+1e-9 < need {
		return fmt.Errorf("「%s %s」库存不足：现有 %.4f %s，需要 %.4f %s",
			mat.Code, mat.Name, qty, mat.Unit, need, mat.Unit)
	}
	return nil
}

// ================= 业务关键字段：物料金额与单位换算 =================

// MaterialUnit 取物料的基本单位，取不到时返回空串
func MaterialUnit(tx *gorm.DB, materialID uint) string {
	var unit string
	tx.Model(&model.Material{}).Select("unit").Where("id = ?", materialID).Scan(&unit)
	return unit
}

// BatchNoOf 生成生产批号。
//
// 甲方的批号格式实测是 LQ0012607013-B：
//
//	LQ     企业前缀
//	001    产线/车间编号
//	2607   年月
//	013    流水
//	-B     班次
//
// 这里照这个格式生成，前缀和车间号由调用方传，流水按「同前缀同年月」计数。
func BatchNoOf(tx *gorm.DB, prefix string, deptID uint, at time.Time) (string, error) {
	base := fmt.Sprintf("%s%03d%s", prefix, deptID%1000, at.Format("0601"))
	var last string
	err := tx.Table("wms_stock_log").
		Select("batch_no").
		Where("batch_no LIKE ?", base+"%").
		Order("batch_no desc").Limit(1).Scan(&last).Error
	if err != nil {
		return "", err
	}
	seq := 1
	if len(last) >= len(base)+3 {
		var n int
		if _, e := fmt.Sscanf(last[len(base):len(base)+3], "%03d", &n); e == nil {
			seq = n + 1
		}
	}
	for i := 0; i < 200; i++ {
		candidate := fmt.Sprintf("%s%03d-A", base, seq+i)
		var exist int64
		if e := tx.Model(&model.Stock{}).Where("batch_no = ?", candidate).Count(&exist).Error; e != nil {
			return "", e
		}
		if exist == 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("批号生成失败")
}

// AuditGuard 审核前的通用检查：只有待审核的单据能审核
func AuditGuard(status string) error {
	switch status {
	case model.DocAudited:
		return fmt.Errorf("单据已审核，不能重复审核")
	case model.DocVoided:
		return fmt.Errorf("单据已作废，不能审核")
	}
	return nil
}

// UnauditGuard 弃审前的通用检查
func UnauditGuard(status string) error {
	if status != model.DocAudited {
		return fmt.Errorf("只有已审核的单据可以弃审")
	}
	return nil
}

// DeleteGuard 删除前的通用检查：已审核的单据必须先弃审再删，
// 否则库存已经过账了却把单据删掉，账就乱了。
func DeleteGuard(status string) error {
	if status == model.DocAudited {
		return fmt.Errorf("单据已审核，请先弃审再删除")
	}
	return nil
}
