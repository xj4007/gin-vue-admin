package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 用量与光伏发电量的录入规则。
// 当前数据形态是「全厂合计」：dept_id / area_id / device_id 都为 0，
// 统计时按面积占比分摊到部门/区域（见 docs/energy-carbon-platform.md §7.3）。
// 将来接入真实维度数据时，这三个字段填上值即可，统计会自动改用真实数据。

// RecordID 取当前操作的记录 ID。
// 更新时以 URL 上的 ID 为准（请求体里可能没带），新增时为 0。
func RecordID(c *gin.Context, bodyID uint) uint {
	if c != nil {
		if v, ok := c.Get("crudID"); ok {
			if id, ok := v.(uint); ok {
				return id
			}
		}
	}
	return bodyID
}

func PrepareUsage(c *gin.Context, u *model.EnergyDaily) error {
	if err := checkDate(u.StatDate); err != nil {
		return err
	}
	if u.EnergyType == "" {
		return fmt.Errorf("请选择能源类型")
	}
	if !isKnownEnergy(u.EnergyType) {
		return fmt.Errorf("不支持的能源类型：%s", u.EnergyType)
	}
	if u.UsageAmount < 0 {
		return fmt.Errorf("用量不能为负数，请直接填 0 或留空")
	}

	id := RecordID(c, u.ID)
	// 编辑既有记录时，页面/接口没传 unit、data_source 的情况很常见：
	// 空值代表「沿用原值」，不能把导入时的 Excel 来源和氮气/空气单位覆盖掉。
	if id > 0 {
		var cur model.EnergyDaily
		if err := global.GVA_DB.Select("unit", "data_source").First(&cur, id).Error; err == nil {
			if u.Unit == "" {
				u.Unit = cur.Unit
			}
			if u.DataSource == "" {
				u.DataSource = cur.DataSource
			}
		}
	}
	// 新增记录或原值本身为空才回退到能源类型的默认单位/手工来源。
	if u.Unit == "" {
		u.Unit = model.DefaultUnit(u.EnergyType)
	}
	if u.DataSource == "" {
		u.DataSource = model.SourceManual
	}

	var cnt int64
	err := global.GVA_DB.Model(&model.EnergyDaily{}).
		Where("stat_date = ? AND energy_type = ? AND dept_id = ? AND area_id = ? AND device_id = ? AND id <> ?",
			u.StatDate, u.EnergyType, u.DeptID, u.AreaID, u.DeviceID, id).
		Count(&cnt).Error
	if err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("%s 的%s用量已存在，请直接编辑那条记录", u.StatDate, u.EnergyType)
	}
	return nil
}

func PreparePvDaily(c *gin.Context, p *model.PvDaily) error {
	if err := checkDate(p.StatDate); err != nil {
		return err
	}
	if p.Generation < 0 || p.SelfUse < 0 || p.ExportAmount < 0 {
		return fmt.Errorf("发电量不能为负数")
	}
	// 允许 0.5% 的舍入误差，避免现场抄表小数位对不上就存不进去
	if p.Generation > 0 && p.SelfUse+p.ExportAmount > p.Generation*1.005 {
		return fmt.Errorf("自发自用(%v) + 余电上网(%v) 不能超过发电量(%v)", p.SelfUse, p.ExportAmount, p.Generation)
	}

	id := RecordID(c, p.ID)
	var cnt int64
	err := global.GVA_DB.Model(&model.PvDaily{}).
		Where("stat_date = ? AND pv_device_id = ? AND id <> ?", p.StatDate, p.PvDeviceID, id).
		Count(&cnt).Error
	if err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("%s 已有光伏发电记录，请直接编辑那条记录", p.StatDate)
	}
	return nil
}

// SaveUsageBatch 批量录入：按「日期 + 能源类型 + 维度」做 upsert。
// 批量录入允许覆盖，因为它是按日期区间整体提交的表格，语义就是「这一片数据以我为准」。
func SaveUsageBatch(items []model.EnergyDaily) (saved int, err error) {
	if len(items) == 0 {
		return 0, fmt.Errorf("没有要保存的数据")
	}
	knownTypes := energyTypeSet()
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		for i := range items {
			it := &items[i]
			if err = checkDate(it.StatDate); err != nil {
				return fmt.Errorf("第 %d 行: %w", i+1, err)
			}
			if _, ok := knownTypes[it.EnergyType]; !ok {
				return fmt.Errorf("第 %d 行: 不支持的能源类型 %s", i+1, it.EnergyType)
			}
			if it.UsageAmount < 0 {
				return fmt.Errorf("第 %d 行: 用量不能为负数", i+1)
			}
			var cur model.EnergyDaily
			err = tx.Where("stat_date = ? AND energy_type = ? AND dept_id = ? AND area_id = ? AND device_id = ?",
				it.StatDate, it.EnergyType, it.DeptID, it.AreaID, it.DeviceID).First(&cur).Error
			if err != nil && !isNotFound(err) {
				return err
			}
			if isNotFound(err) {
				if it.Unit == "" {
					it.Unit = model.DefaultUnit(it.EnergyType)
				}
				if it.DataSource == "" {
					it.DataSource = model.SourceManual
				}
				if err = tx.Create(it).Error; err != nil {
					return err
				}
				saved++
				continue
			}
			// 页面批量保存的 payload 不带 unit / data_source（见 usage.vue），
			// 空值表示沿用原值；否则一次保存就会把 Excel 来源改成手工、
			// 把氮气/空气单位清空（2026-11-27 漂移事件即由这一行为触发）。
			if it.Unit == "" {
				it.Unit = cur.Unit
			}
			if it.Unit == "" {
				it.Unit = model.DefaultUnit(it.EnergyType)
			}
			if it.DataSource == "" {
				it.DataSource = cur.DataSource
			}
			if it.DataSource == "" {
				it.DataSource = model.SourceManual
			}
			cur.UsageAmount = it.UsageAmount
			cur.Unit = it.Unit
			cur.DataSource = it.DataSource
			if it.Remark != "" {
				cur.Remark = it.Remark
			}
			if err = tx.Save(&cur).Error; err != nil {
				return err
			}
			saved++
		}
		return nil
	})
	return saved, err
}

// SavePvDailyBatch 光伏发电量批量录入，同样按「日期 + 设备」upsert。
func SavePvDailyBatch(items []model.PvDaily) (saved int, err error) {
	if len(items) == 0 {
		return 0, fmt.Errorf("没有要保存的数据")
	}
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		for i := range items {
			it := &items[i]
			if err = checkDate(it.StatDate); err != nil {
				return fmt.Errorf("第 %d 行: %w", i+1, err)
			}
			if it.Generation < 0 {
				return fmt.Errorf("第 %d 行: 发电量不能为负数", i+1)
			}

			var cur model.PvDaily
			err = tx.Where("stat_date = ? AND pv_device_id = ?", it.StatDate, it.PvDeviceID).First(&cur).Error
			if err != nil && !isNotFound(err) {
				return err
			}
			if isNotFound(err) {
				if err = tx.Create(it).Error; err != nil {
					return err
				}
				saved++
				continue
			}
			cur.Generation = it.Generation
			cur.SelfUse = it.SelfUse
			cur.ExportAmount = it.ExportAmount
			if it.Remark != "" {
				cur.Remark = it.Remark
			}
			if err = tx.Save(&cur).Error; err != nil {
				return err
			}
			saved++
		}
		return nil
	})
	return saved, err
}

func checkDate(s string) error {
	if s == "" {
		return fmt.Errorf("请选择日期")
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fmt.Errorf("日期格式应为 YYYY-MM-DD：%s", s)
	}
	return nil
}

func isKnownEnergy(s string) bool {
	_, ok := energyTypeSet()[s]
	return ok
}
