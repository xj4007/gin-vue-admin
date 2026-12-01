package api

import (
	"fmt"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// MasterRoutes 基础数据全部接口。
// 路由与接口权限都从这里派生，新增模块只需在这里追加一组。
var MasterRoutes = buildMasterRoutes()

func buildMasterRoutes() []Route {
	routes := []Route{}
	routes = append(routes, enterpriseRoutes()...)
	routes = append(routes, departmentRoutes()...)
	routes = append(routes, areaRoutes()...)
	routes = append(routes, areaLayoutRoutes()...)
	routes = append(routes, deviceRoutes()...)
	routes = append(routes, meterRoutes()...)
	routes = append(routes, priceRoutes()...)
	routes = append(routes, factorRoutes()...)
	routes = append(routes, kpiTargetRoutes()...)
	routes = append(routes, usageRoutes()...)
	routes = append(routes, pvDeviceRoutes()...)
	routes = append(routes, pvDailyRoutes()...)
	routes = append(routes, importRoutes()...)
	routes = append(routes, analysisRoutes()...)
	routes = append(routes, alarmRoutes()...)
	routes = append(routes, reportRoutes()...)
	routes = append(routes, dashboardRoutes()...)
	routes = append(routes, mfgRoutes()...)
	routes = append(routes, flowRoutes()...)

	// 化工 MES/ERP
	routes = append(routes, mdmRoutes()...)
	routes = append(routes, mdmExtraRoutes()...)
	routes = append(routes, wmsRoutes()...)
	routes = append(routes, purRoutes()...)
	routes = append(routes, mfgChemRoutes()...)
	routes = append(routes, mfgFlowRoutes()...)
	routes = append(routes, salRoutes()...)
	routes = append(routes, costRoutes()...)
	routes = append(routes, devRoutes()...)
	routes = append(routes, qaRoutes()...)

	// 超管专属：业务流程模拟数据（菜单/接口都只授予角色 888）
	routes = append(routes, simulationRoutes()...)
	return routes
}

// ---- 能源用量 ----

// dateRange 把 startDate / endDate 转成日期区间条件。stat_date 存的是 YYYY-MM-DD 字符串，直接比大小即可。
func dateRange(db *gorm.DB, c *gin.Context, column string) *gorm.DB {
	if v := c.Query("startDate"); v != "" {
		db = db.Where(column+" >= ?", v)
	}
	if v := c.Query("endDate"); v != "" {
		db = db.Where(column+" <= ?", v)
	}
	return db
}

func usageRoutes() []Route {
	// 不套部门权限：当前数据形态是全厂合计，只有一个维度，拆分后的部门数据在分析层算
	routes := crudModule[model.EnergyDaily](crudOpts[model.EnergyDaily]{
		path:  "usage",
		title: "用量",
		prepare: func(c *gin.Context, m *model.EnergyDaily) error {
			return service.PrepareUsage(c, m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = dateRange(db, c, "stat_date")
			db = applyEq(db, c, "energyType", "energy_type")
			// areaId 是能源录入页按车间/区域取数用的。
			// 传了具体区域就只查该区域的分表；不传则返回全部（含总表），
			// 这样「数据明细」标签页仍然是全量视图。
			if v := c.Query("areaId"); v != "" {
				db = db.Where("area_id = ?", v)
			}
			return db
		},
	})
	routes = append(routes, route("用量", "usage/batch", "POST", "批量录入用量", func(c *gin.Context) {
		var req struct {
			List []model.EnergyDaily `json:"list"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		saved, err := service.SaveUsageBatch(req.List)
		if err != nil {
			global.GVA_LOG.Error("批量录入用量失败", zap.Error(err))
			response.FailWithMessage(err.Error(), c)
			return
		}
		response.OkWithDetailed(gin.H{"saved": saved}, fmt.Sprintf("已保存 %d 条", saved), c)
	}))
	return routes
}

// ---- 光伏 ----

func pvDeviceRoutes() []Route {
	return crudModule[model.PvDevice](crudOpts[model.PvDevice]{
		path:  "pvDevice",
		title: "光伏设备",
		prepare: func(c *gin.Context, m *model.PvDevice) error {
			if m.Code == "" || m.Name == "" {
				return fmt.Errorf("设备编号和设备名称不能为空")
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name", "code")
			db = applyEq(db, c, "deviceType", "device_type")
			return db
		},
	})
}

func pvDailyRoutes() []Route {
	routes := crudModule[model.PvDaily](crudOpts[model.PvDaily]{
		path:  "pvDaily",
		title: "光伏发电量",
		prepare: func(c *gin.Context, m *model.PvDaily) error {
			return service.PreparePvDaily(c, m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = dateRange(db, c, "stat_date")
			if v := c.Query("pvDeviceId"); v != "" {
				db = db.Where("pv_device_id = ?", v)
			}
			return db
		},
	})
	routes = append(routes, route("光伏发电量", "pvDaily/batch", "POST", "批量录入光伏发电量", func(c *gin.Context) {
		var req struct {
			List []model.PvDaily `json:"list"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		saved, err := service.SavePvDailyBatch(req.List)
		if err != nil {
			global.GVA_LOG.Error("批量录入光伏发电量失败", zap.Error(err))
			response.FailWithMessage(err.Error(), c)
			return
		}
		response.OkWithDetailed(gin.H{"saved": saved}, fmt.Sprintf("已保存 %d 条", saved), c)
	}))
	return routes
}

// ---- 甲方模板一键导入 ----

func importRoutes() []Route {
	return []Route{
		route("数据导入", "import/master", "POST", "导入甲方模板Excel", func(c *gin.Context) {
			fh, err := c.FormFile("file")
			if err != nil {
				response.FailWithMessage("请选择要上传的 Excel 文件", c)
				return
			}
			f, err := fh.Open()
			if err != nil {
				response.FailWithMessage("无法读取上传文件", c)
				return
			}
			defer f.Close()
			res, err := service.ImportMaster(f, c.Query("dryRun") == "1")
			if err != nil {
				global.GVA_LOG.Error("导入失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(gin.H{"result": res}, "导入完成", c)
		}),
		route("数据导入", "import/chemDemo", "POST", "生成化工演示数据", func(c *gin.Context) {
			var req struct {
				Months int `json:"months"`
			}
			_ = c.ShouldBindJSON(&req)
			if req.Months <= 0 {
				req.Months = 6
			}
			confirm := c.Query("confirm") == "yes"
			res, err := service.GenerateChemDemo(req.Months, confirm)
			if err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(res, "化工演示数据生成完成", c)
		}),
		route("数据导入", "import/demo", "POST", "生成24个月演示数据", func(c *gin.Context) {
			// 破坏性操作：会写入/覆盖整个区间的用量。必须显式确认，避免误点。
			if c.Query("confirm") != "yes" {
				response.FailWithMessage("演示数据会覆盖整个区间的用量，请带 confirm=yes 再次调用", c)
				return
			}
			months, _ := strconv.Atoi(c.DefaultQuery("months", "24"))
			res, err := service.GenerateDemoData(months)
			if err != nil {
				global.GVA_LOG.Error("生成演示数据失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(res, fmt.Sprintf("已生成 %d 天演示数据", res.Days), c)
		}),
	}
}

// ---- 企业档案（单行，只有读和存，没有列表/删除） ----

func enterpriseRoutes() []Route {
	return []Route{
		route("企业档案", "enterprise/find", "GET", "获取企业档案", func(c *gin.Context) {
			e, err := service.GetEnterprise()
			if err != nil {
				global.GVA_LOG.Error("获取企业档案失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"reData": e}, "获取成功", c)
		}),
		route("企业档案", "enterprise/update", "PUT", "保存企业档案", func(c *gin.Context) {
			var e model.Enterprise
			if err := c.ShouldBindJSON(&e); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.SaveEnterprise(&e); err != nil {
				global.GVA_LOG.Error("保存企业档案失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("保存成功", c)
		}),
	}
}

// ---- 区域 ----

func areaRoutes() []Route {
	return crudModule[model.Area](crudOpts[model.Area]{
		path:   "area",
		title:  "区域",
		scoped: true,
		prepare: func(c *gin.Context, m *model.Area) error {
			return service.PrepareArea(m)
		},
		guard: service.GuardDeleteArea,
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name", "code")
			db = applyEq(db, c, "areaType", "area_type")
			if v := c.Query("deptId"); v != "" {
				db = db.Where("dept_id = ?", v)
			}
			return db
		},
	})
}

// ---- 厂区布局（3D 场景的楼块位置） ----

func areaLayoutRoutes() []Route {
	return []Route{
		route("区域", "area/saveLayout", "POST", "保存厂区布局", func(c *gin.Context) {
			var req struct {
				List []service.AreaPos `json:"list"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.SaveAreaLayout(req.List); err != nil {
				global.GVA_LOG.Error("保存厂区布局失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("布局已保存", c)
		}),
	}
}

// ---- 设备 ----

func deviceRoutes() []Route {
	routes := crudModule[model.Device](crudOpts[model.Device]{
		path:   "device",
		title:  "设备",
		scoped: true,
		prepare: func(c *gin.Context, m *model.Device) error {
			if err := service.PrepareDevice(m); err != nil {
				return err
			}
			return service.PrepareDeviceExt(m)
		},
		guard:  service.GuardDeleteDevice,
		filter: filterDeviceList,
	})
	return append(routes, deviceExcelRoutes()...)
}

func filterDeviceList(db *gorm.DB, c *gin.Context) *gorm.DB {
	db = applyKeyword(db, c.Query("keyword"), "name", "code")
	db = applyEq(db, c, "deviceType", "device_type")
	db = applyEq(db, c, "deviceClass", "device_class")
	db = applyEq(db, c, "deptId", "dept_id")
	db = applyEq(db, c, "areaId", "area_id")
	if v := c.Query("location"); v != "" {
		db = db.Where("location LIKE ?", "%"+v+"%")
	}
	return applyEq(db, c, "status", "status")
}

// ---- 仪表 ----

func meterRoutes() []Route {
	return crudModule[model.Meter](crudOpts[model.Meter]{
		path:   "meter",
		title:  "仪表",
		scoped: true,
		prepare: func(c *gin.Context, m *model.Meter) error {
			return service.PrepareMeter(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name", "code", "install_location")
			db = applyEq(db, c, "meterType", "meter_type")
			db = applyEq(db, c, "energyType", "energy_type")
			if v := c.Query("areaId"); v != "" {
				db = db.Where("area_id = ?", v)
			}
			return db
		},
	})
}

// ---- 价格方案（含分时时段子表） ----

func priceRoutes() []Route {
	routes := crudModule[model.EnergyPrice](crudOpts[model.EnergyPrice]{
		path:  "price",
		title: "价格方案",
		prepare: func(c *gin.Context, m *model.EnergyPrice) error {
			return service.PreparePrice(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name", "code")
			db = applyEq(db, c, "energyType", "energy_type")
			return db
		},
	})
	routes = append(routes,
		route("价格方案", "price/periods", "GET", "获取分时时段", func(c *gin.Context) {
			priceID, err := strconv.Atoi(c.Query("priceId"))
			if err != nil || priceID <= 0 {
				response.FailWithMessage("priceId 不合法", c)
				return
			}
			list, err := service.GetPricePeriods(uint(priceID))
			if err != nil {
				global.GVA_LOG.Error("获取分时时段失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"list": list}, "获取成功", c)
		}),
		route("价格方案", "price/savePeriods", "POST", "保存分时时段", func(c *gin.Context) {
			var req struct {
				PriceID uint                `json:"priceId"`
				List    []model.PricePeriod `json:"list"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.SavePricePeriods(req.PriceID, req.List); err != nil {
				global.GVA_LOG.Error("保存分时时段失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("保存成功", c)
		}),
	)
	return routes
}

// ---- 排放因子 ----

func factorRoutes() []Route {
	return crudModule[model.Factor](crudOpts[model.Factor]{
		path:  "factor",
		title: "排放因子",
		prepare: func(c *gin.Context, m *model.Factor) error {
			if err := service.PrepareFactor(m); err != nil {
				return err
			}
			return service.GuardFactorUnique(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyEq(db, c, "energyType", "energy_type")
			db = applyEq(db, c, "scope", "scope")
			return db
		},
	})
}

// ---- KPI 目标 ----

func kpiTargetRoutes() []Route {
	return crudModule[model.KpiTarget](crudOpts[model.KpiTarget]{
		path:  "kpiTarget",
		title: "KPI目标",
		prepare: func(c *gin.Context, m *model.KpiTarget) error {
			return service.PrepareKpiTarget(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyEq(db, c, "year", "year")
			db = applyEq(db, c, "targetType", "target_type")
			return db
		},
	})
}
