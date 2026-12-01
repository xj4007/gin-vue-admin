package api

import (
	"fmt"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 化工 MES/ERP 主数据模块。
//
// 这些表都是单表增删改查，直接复用 crudModule，
// 每种表只需要写「校验」和「搜索条件」两处差异。

func mdmRoutes() []Route {
	routes := []Route{}
	routes = append(routes, materialRoutes()...)
	routes = append(routes, supplierRoutes()...)
	routes = append(routes, customerRoutes()...)
	routes = append(routes, warehouseRoutes()...)
	routes = append(routes, locationRoutes()...)
	routes = append(routes, bomRoutes()...)
	routes = append(routes, routeRoutes()...)
	return routes
}

// ---- 物料主数据 ----

func materialRoutes() []Route {
	routes := crudModule[model.Material](crudOpts[model.Material]{
		path:  "material",
		title: "物料",
		prepare: func(c *gin.Context, m *model.Material) error {
			return service.PrepareMaterial(c, m)
		},
		filter: filterMaterialList,
		guard: func(id uint) error {
			// 有库存或有配方引用的物料不能删，否则历史单据会指向不存在的物料
			var n int64
			if err := global.GVA_DB.Model(&model.Stock{}).Where("material_id = ? AND qty > 0", id).
				Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("该物料还有库存，不能删除")
			}
			if err := global.GVA_DB.Model(&model.BomLine{}).Where("material_id = ?", id).
				Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("该物料已被配方引用，不能删除")
			}
			return nil
		},
	})
	// 配方/单据编辑时要按物料类别过滤可选的投料物料。
	// category 单类别（兼容旧调用），categories 逗号分隔多类别（配方用：原料,辅料,半成品）。
	routes = append(routes, route("物料", "material/rawOptions", "GET", "可选投料物料", func(c *gin.Context) {
		categories := []string{}
		if v := c.Query("categories"); v != "" {
			for _, s := range strings.Split(v, ",") {
				if s = strings.TrimSpace(s); s != "" {
					categories = append(categories, s)
				}
			}
		} else if v := c.Query("category"); v != "" {
			categories = append(categories, v)
		}
		list, err := service.MaterialOptionsByCategories(categories)
		if err != nil {
			responseFail(c, err)
			return
		}
		responseOkList(c, list)
	}))
	return append(routes, materialExcelRoutes()...)
}

func filterMaterialList(db *gorm.DB, c *gin.Context) *gorm.DB {
	db = applyKeyword(db, c.Query("keyword"), "code", "name", "spec")
	db = applyEq(db, c, "category", "category")
	db = applyEq(db, c, "materialRole", "material_role")
	return applyEq(db, c, "status", "status")
}

// ---- 供应商 ----

func supplierRoutes() []Route {
	return crudModule[model.Supplier](crudOpts[model.Supplier]{
		path:  "supplier",
		title: "供应商",
		prepare: func(c *gin.Context, s *model.Supplier) error {
			if s.Name == "" {
				return fmt.Errorf("供应商名称不能为空")
			}
			if s.Code == "" {
				return fmt.Errorf("供应商编码不能为空")
			}
			if s.Status == "" {
				s.Status = "启用"
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name", "short_name")
			return applyEq(db, c, "status", "status")
		},
		guard: func(id uint) error {
			var n int64
			if err := global.GVA_DB.Model(&model.PurOrder{}).Where("supplier_id = ?", id).
				Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("该供应商已有采购订单，不能删除")
			}
			return nil
		},
	})
}

// ---- 客户 ----

func customerRoutes() []Route {
	return crudModule[model.Customer](crudOpts[model.Customer]{
		path:  "customer",
		title: "客户",
		prepare: func(c *gin.Context, s *model.Customer) error {
			if s.Name == "" {
				return fmt.Errorf("客户名称不能为空")
			}
			if s.Code == "" {
				return fmt.Errorf("客户编码不能为空")
			}
			if s.Status == "" {
				s.Status = "启用"
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name", "short_name")
			return applyEq(db, c, "status", "status")
		},
	})
}

// ---- 仓库 / 仓位 ----

func warehouseRoutes() []Route {
	return crudModule[model.Warehouse](crudOpts[model.Warehouse]{
		path:  "warehouse",
		title: "仓库",
		prepare: func(c *gin.Context, w *model.Warehouse) error {
			if w.Name == "" {
				return fmt.Errorf("仓库名称不能为空")
			}
			if w.Code == "" {
				return fmt.Errorf("仓库编码不能为空")
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			return applyKeyword(db, c.Query("keyword"), "code", "name")
		},
		guard: func(id uint) error {
			var n int64
			if err := global.GVA_DB.Model(&model.Stock{}).Where("warehouse_id = ? AND qty > 0", id).
				Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("该仓库还有库存，不能删除")
			}
			return nil
		},
	})
}

func locationRoutes() []Route {
	return crudModule[model.Location](crudOpts[model.Location]{
		path:  "location",
		title: "仓位",
		prepare: func(c *gin.Context, l *model.Location) error {
			if l.Name == "" {
				return fmt.Errorf("仓位名称不能为空")
			}
			if l.Code == "" {
				return fmt.Errorf("仓位编码不能为空")
			}
			if l.WarehouseID == 0 {
				return fmt.Errorf("请选择所属仓库")
			}
			if l.CurrentM3 > l.CapacityM3 && l.CapacityM3 > 0 {
				return fmt.Errorf("当前液位 %.2f m³ 超过容量 %.2f m³", l.CurrentM3, l.CapacityM3)
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name")
			if v := c.Query("warehouseId"); v != "" {
				db = db.Where("warehouse_id = ?", v)
			}
			return applyEq(db, c, "type", "type")
		},
		guard: func(id uint) error {
			var n int64
			if err := global.GVA_DB.Model(&model.Stock{}).Where("location_id = ? AND qty > 0", id).
				Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("该仓位还有库存，不能删除")
			}
			return nil
		},
	})
}

// ---- 配方（头+行）----

func bomRoutes() []Route {
	routes := crudModule[model.Bom](crudOpts[model.Bom]{
		path:  "bom",
		title: "配方",
		prepare: func(c *gin.Context, b *model.Bom) error {
			if b.Name == "" {
				return fmt.Errorf("配方名称不能为空")
			}
			if b.MaterialID == 0 {
				return fmt.Errorf("请选择产出物料")
			}
			if b.OutputQty <= 0 {
				return fmt.Errorf("标准产出量必须大于 0")
			}
			if b.Unit == "" {
				b.Unit = service.MaterialUnit(global.GVA_DB, b.MaterialID)
			}
			if b.Status == "" {
				b.Status = "启用"
			}
			if b.Version == "" {
				b.Version = "V1"
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name")
			return applyEq(db, c, "status", "status")
		},
	})

	// 配方行：单独接口维护，因为配方行没有独立页面
	routes = append(routes,
		route("配方", "bom/lines", "GET", "配方明细", bomLinesHandler),
		route("配方", "bom/saveLines", "POST", "保存配方明细", saveBomLinesHandler),
	)
	return routes
}

func bomLinesHandler(c *gin.Context) {
	id := parseUintQuery(c, "bomId")
	if id == 0 {
		responseFailMsg(c, "缺少配方ID")
		return
	}
	list, err := service.BomLines(id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkList(c, list)
}

func saveBomLinesHandler(c *gin.Context) {
	var req struct {
		BomID uint            `json:"bomId"`
		Lines []model.BomLine `json:"lines"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.BomID == 0 {
		responseFailMsg(c, "参数错误")
		return
	}
	if err := service.SaveBomLines(req.BomID, req.Lines); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "配方明细已保存")
}

// ---- 工艺路线（头+步骤）----

func routeRoutes() []Route {
	routes := crudModule[model.Route](crudOpts[model.Route]{
		path:  "route",
		title: "工艺路线",
		prepare: func(c *gin.Context, r *model.Route) error {
			if r.Name == "" {
				return fmt.Errorf("工艺名称不能为空")
			}
			if r.MaterialID == 0 {
				return fmt.Errorf("请选择适用物料")
			}
			if r.Status == "" {
				r.Status = "启用"
			}
			if r.Version == "" {
				r.Version = "V1"
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name")
			return applyEq(db, c, "status", "status")
		},
	})

	routes = append(routes,
		route("工艺路线", "route/steps", "GET", "工艺步骤", routeStepsHandler),
		route("工艺路线", "route/saveSteps", "POST", "保存工艺步骤", saveRouteStepsHandler),
	)
	return routes
}

func routeStepsHandler(c *gin.Context) {
	id := parseUintQuery(c, "routeId")
	if id == 0 {
		responseFailMsg(c, "缺少工艺ID")
		return
	}
	list, err := service.RouteSteps(id)
	if err != nil {
		responseFail(c, err)
		return
	}
	options, err := service.RouteDeviceClassOptions()
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{"list": list, "deviceClassOptions": options}, "获取成功")
}

func saveRouteStepsHandler(c *gin.Context) {
	var req struct {
		RouteID uint              `json:"routeId"`
		Steps   []model.RouteStep `json:"steps"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.RouteID == 0 {
		responseFailMsg(c, "参数错误")
		return
	}
	if err := service.SaveRouteSteps(req.RouteID, req.Steps); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "工艺步骤已保存")
}
