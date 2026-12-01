package api

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 报表接口。页面取 JSON，下载取 xlsx，两者共用同一个 buildReport，
// 所以页面上的数字和导出的文件不可能对不上。

func reportRoutes() []Route {
	return []Route{
		route("报表", "report/month", "GET", "月度能耗报表", func(c *gin.Context) {
			t, err := buildReport(c, "month")
			writeReport(c, t, err)
		}),
		route("报表", "report/year", "GET", "年度能耗报表", func(c *gin.Context) {
			t, err := buildReport(c, "year")
			writeReport(c, t, err)
		}),
		route("报表", "report/audit", "GET", "能源审计表", func(c *gin.Context) {
			// 和采购/生产等业务报表一样支持 ?export=xlsx；
			// 之前这里固定走 JSON，前端导出拿到的是「获取成功」而不是文件。
			writeOrExport(c, func() (*service.ReportTable, error) {
				return buildReport(c, "audit")
			})
		}),
		// ---- 化工业务报表：采购 / 生产 / 销售 / 库存 / 供应商质量 ----
		route("报表", "report/purchase", "GET", "采购报表", func(c *gin.Context) {
			start, end := c.Query("startDate"), c.Query("endDate")
			writeOrExport(c, func() (*service.ReportTable, error) {
				return service.BuildPurchaseReport(start, end)
			})
		}),
		route("报表", "report/production", "GET", "生产批次报表", func(c *gin.Context) {
			start, end := c.Query("startDate"), c.Query("endDate")
			writeOrExport(c, func() (*service.ReportTable, error) {
				return service.BuildProductionReport(start, end)
			})
		}),
		route("报表", "report/sales", "GET", "销售报表", func(c *gin.Context) {
			start, end := c.Query("startDate"), c.Query("endDate")
			writeOrExport(c, func() (*service.ReportTable, error) {
				return service.BuildSalesReport(start, end)
			})
		}),
		route("报表", "report/stock", "GET", "库存结存报表", func(c *gin.Context) {
			asOf := c.DefaultQuery("asOf", time.Now().Format("2006-01-02"))
			writeOrExport(c, func() (*service.ReportTable, error) {
				return service.BuildStockReport(asOf)
			})
		}),
		route("报表", "report/supplierQuality", "GET", "供应商质量报表", func(c *gin.Context) {
			start, end := c.Query("startDate"), c.Query("endDate")
			writeOrExport(c, func() (*service.ReportTable, error) {
				return service.BuildSupplierQualityReport(start, end)
			})
		}),
		route("报表", "report/export", "GET", "导出报表Excel", func(c *gin.Context) {
			t, err := buildReport(c, c.DefaultQuery("type", "month"))
			if err != nil {
				global.GVA_LOG.Error("生成报表失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			f, err := service.ExportReport(t)
			if err != nil {
				global.GVA_LOG.Error("导出Excel失败", zap.Error(err))
				response.FailWithMessage("导出失败", c)
				return
			}
			defer f.Close()

			name := url.PathEscape(t.Filename)
			c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
			c.Header("Content-Disposition",
				fmt.Sprintf("attachment; filename=report.xlsx; filename*=UTF-8''%s", name))
			if _, err = f.WriteTo(c.Writer); err != nil {
				global.GVA_LOG.Error("写出Excel失败", zap.Error(err))
			}
		}),
	}
}

func writeReport(c *gin.Context, t *service.ReportTable, err error) {
	if err != nil {
		global.GVA_LOG.Error("生成报表失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(t, "获取成功", c)
}

// buildReport 按 type 生成报表。kind 为空时取 ?type=，供导出接口复用。
func buildReport(c *gin.Context, kind string) (*service.ReportTable, error) {
	if kind == "" {
		kind = c.DefaultQuery("type", "month")
	}
	scope, err := scopeOf(c)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "month":
		month := c.DefaultQuery("month", time.Now().Format("2006-01"))
		return service.BuildMonthReport(month, c.DefaultQuery("dim", "dept"), scope)
	case "year":
		year, _ := strconv.Atoi(c.DefaultQuery("year", strconv.Itoa(time.Now().Year())))
		return service.BuildYearReport(year, scope)
	case "audit":
		end := c.DefaultQuery("endDate", time.Now().Format("2006-01-02"))
		start := c.Query("startDate")
		if start == "" {
			if len(end) >= 7 {
				start = end[:7] + "-01"
			} else {
				start = end
			}
		}
		return service.BuildAuditReport(start, end, scope)
	}
	return nil, fmt.Errorf("type 只能是 month / year / audit")
}

// writeOrExport 一套接口两种用：默认返回 JSON 给页面渲染，
// 带 ?export=xlsx 就返回 Excel 文件。
// 两种走同一个报表构造函数，保证页面上的数字和下载的文件一致。
func writeOrExport(c *gin.Context, build func() (*service.ReportTable, error)) {
	t, err := build()
	if err != nil {
		global.GVA_LOG.Error("生成报表失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	if c.Query("export") != "xlsx" {
		response.OkWithDetailed(t, "获取成功", c)
		return
	}

	f, err := service.ExportReport(t)
	if err != nil {
		global.GVA_LOG.Error("导出Excel失败", zap.Error(err))
		response.FailWithMessage("导出失败", c)
		return
	}
	defer f.Close()

	name := url.PathEscape(t.Filename)
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition",
		fmt.Sprintf("attachment; filename=report.xlsx; filename*=UTF-8''%s", name))
	if _, err = f.WriteTo(c.Writer); err != nil {
		global.GVA_LOG.Error("写出Excel失败", zap.Error(err))
	}
}
