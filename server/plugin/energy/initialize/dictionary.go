package initialize

import (
	"context"
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	energy "github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/plugin-tool/utils"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func Dictionary(ctx context.Context) {
	on := true
	dicts := []model.SysDictionary{
		{
			Name: "能源类型", Type: "energy_type", Status: &on, Desc: "能碳平台使用的能源种类",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "电", Value: "电", Sort: 1, Status: &on},
				{Label: "水", Value: "水", Sort: 2, Status: &on},
				{Label: "天然气", Value: "天然气", Sort: 3, Status: &on},
				{Label: "蒸汽", Value: "蒸汽", Sort: 4, Status: &on},
				{Label: "生物质", Value: "生物质", Sort: 5, Status: &on},
				{Label: "柴油", Value: "柴油", Sort: 6, Status: &on},
				{Label: "汽油", Value: "汽油", Sort: 7, Status: &on},
				{Label: "原煤", Value: "原煤", Sort: 8, Status: &on},
			},
		},
		{
			Name: "区域类型", Type: "area_type", Status: &on, Desc: "区域/建筑类型",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "生产车间", Value: "生产车间", Sort: 1, Status: &on},
				{Label: "办公", Value: "办公", Sort: 2, Status: &on},
				{Label: "仓储", Value: "仓储", Sort: 3, Status: &on},
				{Label: "动力", Value: "动力", Sort: 4, Status: &on},
				{Label: "实验", Value: "实验", Sort: 5, Status: &on},
				{Label: "后勤", Value: "后勤", Sort: 6, Status: &on},
			},
		},
		{
			Name: "设备类型", Type: "device_type", Status: &on, Desc: "设备台账类型",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "生产设备", Value: "生产设备", Sort: 1, Status: &on},
				{Label: "检测设备", Value: "检测设备", Sort: 2, Status: &on},
				{Label: "动力设备", Value: "动力设备", Sort: 3, Status: &on},
				{Label: "暖通设备", Value: "暖通设备", Sort: 4, Status: &on},
				{Label: "照明设备", Value: "照明设备", Sort: 5, Status: &on},
				{Label: "光伏设备", Value: "光伏设备", Sort: 6, Status: &on},
			},
		},
		{
			Name: "仪表类型", Type: "meter_type", Status: &on, Desc: "计量仪表类型",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "电表", Value: "电表", Sort: 1, Status: &on},
				{Label: "水表", Value: "水表", Sort: 2, Status: &on},
				{Label: "气表", Value: "气表", Sort: 3, Status: &on},
				{Label: "蒸汽表", Value: "蒸汽表", Sort: 4, Status: &on},
			},
		},
		{
			Name: "企业规模", Type: "enterprise_scale", Status: &on, Desc: "企业规模划分",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "大型", Value: "大型", Sort: 1, Status: &on},
				{Label: "中型", Value: "中型", Sort: 2, Status: &on},
				{Label: "小型", Value: "小型", Sort: 3, Status: &on},
				{Label: "微型", Value: "微型", Sort: 4, Status: &on},
			},
		},
		{
			Name: "提醒级别", Type: "alarm_level", Status: &on, Desc: "提醒严重程度",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "紧急", Value: "紧急", Sort: 1, Status: &on},
				{Label: "重要", Value: "重要", Sort: 2, Status: &on},
				{Label: "主要", Value: "主要", Sort: 3, Status: &on},
				{Label: "一般", Value: "一般", Sort: 4, Status: &on},
			},
		},
		{
			Name: "电价时段", Type: "price_period", Status: &on, Desc: "复费率的时段类型",
			SysDictionaryDetails: []model.SysDictionaryDetail{
				{Label: "尖峰", Value: "尖峰", Sort: 1, Status: &on},
				{Label: "高峰", Value: "高峰", Sort: 2, Status: &on},
				{Label: "平段", Value: "平段", Sort: 3, Status: &on},
				{Label: "谷段", Value: "谷段", Sort: 4, Status: &on},
			},
		},
	}
	utils.RegisterDictionaries(dicts...)
	if err := registerDeviceClassDictionary(global.GVA_DB.WithContext(ctx)); err != nil {
		zap.L().Error("注册设备分类字典失败", zap.Error(err))
	}
	// 菜单/字典/接口/历史业务数据里残留的「报警」统一改成「提醒」。
	renameAlarmWording()
}

// registerDeviceClassDictionary 保证「设备分类」字典存在，设备台账和工艺路线工序步骤共用这一份。
func registerDeviceClassDictionary(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		on := true
		var dict model.SysDictionary

		// 已存在「设备分类」字典：尊重用户在字典管理里的增删改，不再重复播种。
		err := tx.Where("type = ?", energy.DeviceClassDictType).First(&dict).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 旧版本只有工序步骤专用的「工序设备类型(route_device_class)」：
		// 原地改名迁移，保留用户已经维护的分类（例如调聚釜、除氢釜）。
		err = tx.Where("type = ?", energy.LegacyRouteDeviceClassDictType).First(&dict).Error
		if err == nil {
			return tx.Model(&dict).Updates(map[string]any{
				"name": "设备分类",
				"type": energy.DeviceClassDictType,
				"desc": "设备台账与工艺路线工序步骤共用的设备分类",
			}).Error
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 首次安装：新建字典并播种默认分类。
		dict = model.SysDictionary{
			Name: "设备分类", Type: energy.DeviceClassDictType, Status: &on,
			Desc: "设备台账与工艺路线工序步骤共用的设备分类",
		}
		if err = tx.Create(&dict).Error; err != nil {
			return err
		}
		classes := energy.DeviceClasses()
		details := make([]model.SysDictionaryDetail, 0, len(classes))
		for i, value := range classes {
			details = append(details, model.SysDictionaryDetail{
				Label: value, Value: value, Sort: i + 1, Status: &on, SysDictionaryID: int(dict.ID),
			})
		}
		return tx.Create(&details).Error
	})
}
