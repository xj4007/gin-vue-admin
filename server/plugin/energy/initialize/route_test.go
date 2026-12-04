package initialize

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	system "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func routeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	old := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() {
		global.GVA_DB = old
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func TestRouteStepParametersRoundTrip(t *testing.T) {
	db := routeTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Route{}, &model.RouteStep{}))
	route := model.Route{Code: "RT-TEST", Name: "测试工艺"}
	require.NoError(t, db.Create(&route).Error)

	var steps []model.RouteStep
	require.NoError(t, json.Unmarshal([]byte(`[
		{"stepName":"步骤一","stdHours":"8-12","temperature":"65-72℃","pressure":"180-230 kPa"},
		{"stepName":"步骤二","deviceClass":"旧设备","stdHours":"连续","temperature":"常温","pressure":""},
		{"stepName":"步骤三","stdHours":24.00,"temperature":0,"pressure":0.1250}
	]`), &steps))
	require.NoError(t, service.SaveRouteSteps(route.ID, steps))

	got, err := service.RouteSteps(route.ID)
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, []model.RouteParameter{"8-12", "连续", "24.00"}, []model.RouteParameter{got[0].StdHours, got[1].StdHours, got[2].StdHours})
	require.Equal(t, []model.RouteParameter{"65-72℃", "常温", "0"}, []model.RouteParameter{got[0].Temperature, got[1].Temperature, got[2].Temperature})
	require.Equal(t, []model.RouteParameter{"180-230 kPa", "", "0.1250"}, []model.RouteParameter{got[0].Pressure, got[1].Pressure, got[2].Pressure})
	require.Equal(t, "旧设备", got[1].DeviceClass)
	require.Equal(t, 3, got[2].Seq)
	encoded, err := json.Marshal(got[2])
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"pressure":"0.1250"`)
	for _, invalid := range []model.RouteParameter{"-1", model.RouteParameter(strings.Repeat("时", model.RouteParameterMaxLength+1))} {
		require.Error(t, service.SaveRouteSteps(route.ID, []model.RouteStep{{StepName: "无效步骤", StdHours: invalid}}))
	}
	unchanged, err := service.RouteSteps(route.ID)
	require.NoError(t, err)
	require.Equal(t, got, unchanged)
}

func TestRouteStepParameterMigration(t *testing.T) {
	db := routeTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE mdm_route_step (`+
		`id INTEGER PRIMARY KEY AUTOINCREMENT, created_at datetime, updated_at datetime, deleted_at datetime, `+
		`route_id INTEGER, seq INTEGER, step_name TEXT, device_class TEXT, `+
		`std_hours DECIMAL(8,2), temperature DECIMAL(8,2), pressure DECIMAL(8,4), description TEXT)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO mdm_route_step (route_id, seq, step_name, std_hours, temperature, pressure)
		VALUES (1, 1, 'existing', 24.5, 65, 0.125)`).Error)
	require.NoError(t, db.AutoMigrate(&model.RouteStep{}))

	steps, err := service.RouteSteps(1)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	require.Equal(t, model.RouteParameter("24.5"), steps[0].StdHours)
	require.Equal(t, model.RouteParameter("65"), steps[0].Temperature)
	require.Equal(t, model.RouteParameter("0.125"), steps[0].Pressure)
}

func TestDeviceClassDictionary(t *testing.T) {
	db := routeTestDB(t)
	require.NoError(t, db.AutoMigrate(&system.SysDictionary{}, &system.SysDictionaryDetail{}))
	require.NoError(t, registerDeviceClassDictionary(db))
	options, err := service.DeviceClassOptions()
	require.NoError(t, err)
	require.Len(t, options, len(model.DeviceClasses()))
	require.Equal(t, "反应釜", options[0].Value)

	var dict system.SysDictionary
	require.NoError(t, db.Where("type = ?", model.DeviceClassDictType).First(&dict).Error)
	require.Equal(t, "设备分类", dict.Name)
	details := db.Where("sys_dictionary_id = ?", dict.ID)
	require.NoError(t, details.Where("value = ?", "反应釜").Delete(&system.SysDictionaryDetail{}).Error)
	require.NoError(t, db.Model(&system.SysDictionaryDetail{}).Where("sys_dictionary_id = ? AND value = ?", dict.ID, "精馏塔").Update("status", false).Error)
	on := true
	require.NoError(t, db.Create(&system.SysDictionaryDetail{SysDictionaryID: int(dict.ID), Label: "冷却机", Value: "cooler", Status: &on}).Error)
	require.NoError(t, registerDeviceClassDictionary(db))

	options, err = service.DeviceClassOptions()
	require.NoError(t, err)
	require.Len(t, options, len(model.DeviceClasses())-1)
	require.Equal(t, service.DeviceClassOption{Label: "冷却机", Value: "cooler"}, options[0])
	for _, option := range options {
		require.NotContains(t, []string{"反应釜", "精馏塔"}, option.Value)
	}
}

// 旧版本的「工序设备类型」字典要在启动迁移时原地改名为「设备分类」，
// 用户新增的分类不能丢。
func TestDeviceClassDictionaryMigratesLegacyRouteDict(t *testing.T) {
	db := routeTestDB(t)
	require.NoError(t, db.AutoMigrate(&system.SysDictionary{}, &system.SysDictionaryDetail{}))
	on := true
	legacy := system.SysDictionary{Name: "工序设备类型", Type: model.LegacyRouteDeviceClassDictType, Status: &on}
	require.NoError(t, db.Create(&legacy).Error)
	require.NoError(t, db.Create(&system.SysDictionaryDetail{
		SysDictionaryID: int(legacy.ID), Label: "调聚釜", Value: "调聚釜", Sort: 1, Status: &on,
	}).Error)

	require.NoError(t, registerDeviceClassDictionary(db))

	var dict system.SysDictionary
	require.NoError(t, db.Where("type = ?", model.DeviceClassDictType).First(&dict).Error)
	require.Equal(t, legacy.ID, dict.ID)
	require.Equal(t, "设备分类", dict.Name)

	var legacyCount int64
	require.NoError(t, db.Model(&system.SysDictionary{}).Where("type = ?", model.LegacyRouteDeviceClassDictType).Count(&legacyCount).Error)
	require.Zero(t, legacyCount)

	options, err := service.DeviceClassOptions()
	require.NoError(t, err)
	require.Equal(t, []service.DeviceClassOption{{Label: "调聚釜", Value: "调聚釜"}}, options)
}
