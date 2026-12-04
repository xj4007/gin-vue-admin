package initialize

import (
	"context"
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/pkg/errors"
	"go.uber.org/zap"
)

func Gorm(ctx context.Context) {
	err := global.GVA_DB.WithContext(ctx).AutoMigrate(
		new(model.Enterprise),
		new(model.Department),
		new(model.Area),
		new(model.UserDept),
		new(model.Device),
		new(model.DeviceEnergy),
		new(model.Meter),
		new(model.EnergyPrice),
		new(model.PricePeriod),
		new(model.Factor),
		new(model.EnergyDaily),
		new(model.PvDevice),
		new(model.PvDaily),
		new(model.AlarmRule),
		new(model.AlarmRecord),
		new(model.KpiTarget),
		new(model.MfgProduct),
		new(model.MfgPlan),
		new(model.MfgWorkOrder),
		new(model.MfgReport),
		new(model.DevStatusLog),
		new(model.DevMaintainPlan),
		new(model.DevMaintainPlanItem),
		new(model.DevMaintainRecord),
		new(model.DevMaintainRecordItem),
		new(model.DevRepairOrder),
		new(model.DevPredictRule),
		new(model.DevCheckItem),
		new(model.QaItem),
		new(model.QaInspection),
		new(model.QaInspectionDetail),
		new(model.QaInspectionLine),
		new(model.QaSample),

		// 化工 MES/ERP：主数据
		new(model.Material),
		new(model.MaterialSupplier),
		new(model.Supplier),
		new(model.Customer),
		new(model.Warehouse),
		new(model.Location),
		new(model.Bom),
		new(model.BomLine),
		new(model.Route),
		new(model.RouteStep),
		new(model.Team),
		new(model.Unit),
		new(model.MaterialLink),

		// 仓储
		new(model.Stock),
		new(model.StockLog),
		new(model.Weighbridge),

		// 采购
		new(model.PurOrder),
		new(model.PurOrderLine),
		new(model.PurReceiptNotice),
		new(model.PurReceiptNoticeLine),
		new(model.PurInbound),
		new(model.PurInboundLine),
		new(model.PurReturn),
		new(model.PurReturnLine),

		// 生产（化工批次）
		new(model.MfgFeeding),
		new(model.MfgFeedingLine),
		new(model.MfgInbound),
		new(model.MfgInboundLine),
		new(model.MfgByproduct),
		new(model.MfgReturn),
		new(model.MfgReturnLine),
		new(model.MfgRequisition),
		new(model.MfgRequisitionLine),

		// 销售
		new(model.SalOrder),
		new(model.SalOrderLine),
		new(model.SalDeliveryNotice),
		new(model.SalDeliveryNoticeLine),
		new(model.SalOutbound),
		new(model.SalOutboundLine),
		new(model.SalReturn),
		new(model.SalReturnLine),

		// 批次成本
		new(model.BatchCost),
	)
	if err != nil {
		err = errors.Wrap(err, "能碳平台建表失败!")
		zap.L().Error(fmt.Sprintf("%+v", err))
		return
	}
	seedFactors()

	// 生产域新增字段/派生状态的启动回填：
	// 老工单补计划号、按入库明细重算入库状态，计划按工单执行情况重算状态。
	// 失败不影响启动，下次启动会再试一次。
	if err := service.BackfillMfgStatuses(); err != nil {
		zap.L().Error("回填生产工单/计划状态失败", zap.Error(err))
	}
}
