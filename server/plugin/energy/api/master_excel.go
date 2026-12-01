package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxMasterImportBytes = 5 << 20
const masterXLSXContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func materialExcelRoutes() []Route {
	return []Route{
		route("物料", "material/importTemplate", "GET", "下载物料导入模板", downloadMaterialTemplate),
		route("物料", "material/import", "POST", "批量导入物料", importMaterials),
		route("物料", "material/export", "GET", "导出物料列表", exportMaterials),
	}
}

func deviceExcelRoutes() []Route {
	return []Route{
		route("设备", "device/importTemplate", "GET", "下载设备导入模板", downloadDeviceTemplate),
		route("设备", "device/import", "POST", "批量导入设备", importDevices),
		route("设备", "device/export", "GET", "导出设备台账", exportDevices),
	}
}

// downloadMaterialTemplate
// @Tags     能碳物料
// @Summary  下载与物料列表字段一致的 Excel 导入模板
// @Security ApiKeyAuth
// @Produce  application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Success  200 {file} file "Excel 文件"
// @Router   /energy/material/importTemplate [get]
func downloadMaterialTemplate(c *gin.Context) {
	f, err := service.MaterialExcelTemplate()
	writeMasterWorkbook(c, "物料主数据导入模板.xlsx", f, err)
}

// downloadDeviceTemplate
// @Tags     能碳设备
// @Summary  下载与设备台账列表字段一致的 Excel 导入模板
// @Security ApiKeyAuth
// @Produce  application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Success  200 {file} file "Excel 文件"
// @Router   /energy/device/importTemplate [get]
func downloadDeviceTemplate(c *gin.Context) {
	f, err := service.DeviceExcelTemplate()
	writeMasterWorkbook(c, "设备台账导入模板.xlsx", f, err)
}

// importMaterials
// @Tags     能碳物料
// @Summary  批量新增物料，任一行失败时整批不写入
// @Security ApiKeyAuth
// @Accept   mpfd
// @Produce  json
// @Param    file formData file true "物料 .xlsx 文件，最多 5 MB、5000 行"
// @Success  200 {object} response.Response{data=service.MasterExcelResult} "导入结果或校验失败明细"
// @Router   /energy/material/import [post]
func importMaterials(c *gin.Context) {
	handleMasterImport(c, service.ImportMaterialExcel)
}

// importDevices
// @Tags     能碳设备
// @Summary  批量新增设备，按部门数据权限校验且整批写入
// @Security ApiKeyAuth
// @Accept   mpfd
// @Produce  json
// @Param    file formData file true "设备 .xlsx 文件，最多 5 MB、5000 行"
// @Success  200 {object} response.Response{data=service.MasterExcelResult} "导入结果或校验失败明细"
// @Router   /energy/device/import [post]
func importDevices(c *gin.Context) {
	scope, err := scopeOf(c)
	if err != nil {
		failMasterExcel(c, "读取部门数据权限", err)
		return
	}
	handleMasterImport(c, func(r io.Reader) (service.MasterExcelResult, error) {
		return service.ImportDeviceExcel(r, scope)
	})
}

// exportMaterials
// @Tags     能碳物料
// @Summary  导出符合列表筛选条件的全部物料
// @Security ApiKeyAuth
// @Produce  application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param    keyword query string false "编码、名称或规格"
// @Param    category query string false "类别"
// @Param    materialRole query string false "物料角色"
// @Param    status query string false "状态"
// @Success  200 {file} file "Excel 文件"
// @Router   /energy/material/export [get]
func exportMaterials(c *gin.Context) {
	exportMasterList(c, "物料主数据.xlsx", filterMaterialList, nil, service.ExportMaterialExcel)
}

// exportDevices
// @Tags     能碳设备
// @Summary  导出符合列表筛选条件及部门数据权限的全部设备
// @Security ApiKeyAuth
// @Produce  application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param    keyword query string false "名称或编号"
// @Param    areaId query int false "区域 ID"
// @Param    deptId query int false "部门 ID"
// @Param    deviceClass query string false "设备分类"
// @Param    deviceType query string false "设备类型"
// @Param    location query string false "安装位置（模糊匹配）"
// @Param    status query string false "状态"
// @Success  200 {file} file "Excel 文件"
// @Router   /energy/device/export [get]
func exportDevices(c *gin.Context) {
	scope, err := scopeOf(c)
	if err != nil {
		failMasterExcel(c, "读取部门数据权限", err)
		return
	}
	exportMasterList(c, "设备台账.xlsx", filterDeviceList, deptScope(scope), service.ExportDeviceExcel)
}

func exportMasterList[T model.Material | model.Device](c *gin.Context, filename string,
	filter func(*gorm.DB, *gin.Context) *gorm.DB, scope func(*gorm.DB) *gorm.DB,
	build func([]T) (*excelize.File, error),
) {
	list, _, err := service.CrudList[T](1, 0, func(db *gorm.DB) *gorm.DB { return filter(db, c) }, scope)
	if err != nil {
		failMasterExcel(c, "查询导出数据", err)
		return
	}
	f, err := build(list)
	writeMasterWorkbook(c, filename, f, err)
}

func writeMasterWorkbook(c *gin.Context, filename string, f *excelize.File, err error) {
	if err != nil {
		failMasterExcel(c, "生成 Excel", err)
		return
	}
	defer f.Close()
	buf, err := f.WriteToBuffer()
	if err != nil {
		failMasterExcel(c, "生成 Excel", err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=master-data.xlsx; filename*=UTF-8''"+url.PathEscape(filename))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, masterXLSXContentType, buf.Bytes())
}

func handleMasterImport(c *gin.Context, run func(io.Reader) (service.MasterExcelResult, error)) {
	// 额外留出 multipart 文件名、边界等请求开销。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMasterImportBytes+(64<<10))
	header, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.FailWithMessage("Excel 文件不能超过 5 MB", c)
		} else {
			response.FailWithMessage("请选择要上传的 .xlsx 文件", c)
		}
		return
	}
	if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
		response.FailWithMessage("请上传 .xlsx 文件", c)
		return
	}
	if header.Size > maxMasterImportBytes {
		response.FailWithMessage("Excel 文件不能超过 5 MB", c)
		return
	}
	file, err := header.Open()
	if err != nil {
		failMasterExcel(c, "读取上传的 Excel", err)
		return
	}
	defer file.Close()
	result, err := run(file)
	var invalid service.MasterExcelInputError
	switch {
	case errors.As(err, &invalid):
		response.FailWithMessage(invalid.Error(), c)
	case err != nil:
		failMasterExcel(c, "导入 Excel", err)
	case len(result.Issues) != 0:
		response.FailWithDetailed(result, fmt.Sprintf("%d 行校验失败，本次导入 0 条", len(result.Issues)), c)
	default:
		response.OkWithDetailed(result, fmt.Sprintf("已导入 %d 条", result.Imported), c)
	}
}

func failMasterExcel(c *gin.Context, action string, err error) {
	global.GVA_LOG.Error(action+"失败", zap.Error(err))
	response.FailWithMessage(action+"失败，请重试", c)
}
