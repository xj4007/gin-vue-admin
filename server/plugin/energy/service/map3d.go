package service

import (
	"fmt"
	"math"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 3D 厂区场景的数据。
//
// 楼块的相对位置不是真实坐标 —— 甲方模板里只有面积，没有位置。
// 所以位置来自「厂区布局」页手工摆放（ent_area.pos_x / pos_y）；
// 一条都没摆过时，后端按平方网格自动排一版，前端能直接看到场景，
// 不会因为「还没布局」而是一片空白。

type PlantArea struct {
	ID         uint    `json:"id"`
	Name       string  `json:"name"`
	AreaM2     float64 `json:"areaM2"`
	AreaType   string  `json:"areaType"`
	Floors     int     `json:"floors"`
	PosX       int     `json:"posX"`
	PosY       int     `json:"posY"`
	Tce        float64 `json:"tce"`
	Cost       float64 `json:"cost"`
	Intensity  float64 `json:"intensity"` // kgce/m²
	HasPv      bool    `json:"hasPv"`
	PvCapacity float64 `json:"pvCapacity"`

	// 化工维度：光看能耗不够，还要知道这片区域在生产什么、产了多少
	DeviceCount int     `json:"deviceCount"` // 该区域设备台数
	BatchCount  int     `json:"batchCount"`  // 该月生产批次数
	OutputQty   float64 `json:"outputQty"`   // 该月合格产出
	AvgYield    float64 `json:"avgYield"`    // 平均收率
}

type PlantMap struct {
	Month        string      `json:"month"`
	Areas        []PlantArea `json:"areas"`
	GridSize     int         `json:"gridSize"`
	TotalTce     float64     `json:"totalTce"`
	TotalCost    float64     `json:"totalCost"`
	MaxIntensity float64     `json:"maxIntensity"`
	AutoLayout   bool        `json:"autoLayout"`
	PowerStation *PlantArea  `json:"powerStation"`
}

// GetPlantMap 3D 厂区数据。区域用量按设备功率模型占比分摊，已用总表校准。
func GetPlantMap(month string) (*PlantMap, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	start, end, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	energies, err := aggEnergies(start, end)
	if err != nil {
		return nil, err
	}
	var totalTce, totalCost float64
	for _, e := range energies {
		totalTce += e.Tce
		totalCost += e.Cost
	}

	var areas []model.Area
	if err = global.GVA_DB.Order("id asc").Find(&areas).Error; err != nil {
		return nil, err
	}

	// 分摊权重改设备功率模型，不再用面积占比
	aShares, _, err := areaShares(start, end)
	if err != nil {
		return nil, err
	}

	// 光伏：按区域汇总装机容量
	pvCap := map[uint]float64{}
	var pvs []model.PvDevice
	if err = global.GVA_DB.Select("area_id, capacity").Find(&pvs).Error; err != nil {
		return nil, err
	}
	for _, p := range pvs {
		pvCap[p.AreaID] += p.Capacity
	}

	out := make([]PlantArea, 0, len(areas))
	maxIntensity := 0.0
	for _, a := range areas {
		share := aShares[a.ID]
		pa := PlantArea{
			ID: a.ID, Name: a.Name, AreaM2: a.AreaM2, AreaType: a.AreaType,
			Floors: a.Floors, PosX: a.PosX, PosY: a.PosY,
			Tce: roundN(totalTce*share, 3), Cost: roundN(totalCost*share, 2),
		}
		if a.Floors <= 0 {
			pa.Floors = 1
		}
		if a.AreaM2 > 0 {
			pa.Intensity = roundN(pa.Tce*1000/a.AreaM2, 3)
		}
		if cap, ok := pvCap[a.ID]; ok && cap > 0 {
			pa.HasPv = true
			pa.PvCapacity = cap
		}
		if pa.Intensity > maxIntensity {
			maxIntensity = pa.Intensity
		}
		out = append(out, pa)
	}

	// 化工维度补充：设备台数、该月批次、合格产出、收率、结存
	// 设备挂在区域上，生产订单挂在设备上 —— 顺着这条链就能把产量归到区域
	type devArea struct {
		ID     uint
		AreaID uint
	}
	var devs []devArea
	global.GVA_DB.Model(&model.Device{}).Select("id", "area_id").Find(&devs)
	areaOfDev := map[uint]uint{}
	devCountByArea := map[uint]int{}
	for _, d := range devs {
		areaOfDev[d.ID] = d.AreaID
		if d.AreaID > 0 {
			devCountByArea[d.AreaID]++
		}
	}

	// 该月已审核生产入库，按批号 → 订单 → 设备 → 区域归集
	var inLines []struct {
		MaterialID uint
		BatchNo    string
		Qty        float64
	}
	global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("l.material_id, l.batch_no, l.qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).Find(&inLines)

	var orders []struct {
		BatchNo   string
		DeviceID  uint
		YieldRate float64
	}
	global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Select("batch_no, device_id, yield_rate").
		Where("start_date >= ? AND start_date <= ?", start, end).Find(&orders)
	areaOfBatch := map[string]uint{}
	yieldSum := map[uint]float64{}
	yieldN := map[uint]int{}
	batchByArea := map[uint]map[string]bool{}
	for _, o := range orders {
		a := areaOfDev[o.DeviceID]
		areaOfBatch[o.BatchNo] = a
		if a > 0 {
			if batchByArea[a] == nil {
				batchByArea[a] = map[string]bool{}
			}
			batchByArea[a][o.BatchNo] = true
			if o.YieldRate > 0 {
				yieldSum[a] += o.YieldRate
				yieldN[a]++
			}
		}
	}
	outputByArea := map[uint]float64{}
	for _, l := range inLines {
		outputByArea[areaOfBatch[l.BatchNo]] += l.Qty
	}

	for i := range out {
		id := out[i].ID
		out[i].DeviceCount = devCountByArea[id]
		out[i].BatchCount = len(batchByArea[id])
		out[i].OutputQty = roundN(outputByArea[id], 4)
		if yieldN[id] > 0 {
			out[i].AvgYield = roundN(yieldSum[id]/float64(yieldN[id]), 4)
		}
	}

	res := &PlantMap{
		Month: month, Areas: out, TotalTce: roundN(totalTce, 3),
		TotalCost: roundN(totalCost, 2), MaxIntensity: maxIntensity,
	}

	// 一个都没摆过就自动排
	placed := false
	for _, a := range out {
		if a.PosX > 0 || a.PosY > 0 {
			placed = true
			break
		}
	}
	if !placed && len(out) > 0 {
		res.AutoLayout = true
		grid := int(math.Ceil(math.Sqrt(float64(len(out)))))
		if grid < 2 {
			grid = 2
		}
		res.GridSize = grid
		for i := range res.Areas {
			res.Areas[i].PosX = i%grid + 1
			res.Areas[i].PosY = i/grid + 1
		}
		// 自动布局时把 powerStation 也指向同一份数据
		for i := range res.Areas {
			if res.Areas[i].AreaType == "动力" {
				ps := res.Areas[i]
				res.PowerStation = &ps
				break
			}
		}
		return res, nil
	}

	maxX, maxY := 1, 1
	for _, a := range out {
		if a.PosX > maxX {
			maxX = a.PosX
		}
		if a.PosY > maxY {
			maxY = a.PosY
		}
	}
	res.GridSize = maxX
	if maxY > maxX {
		res.GridSize = maxY
	}
	for i := range res.Areas {
		if res.Areas[i].AreaType == "动力" {
			ps := res.Areas[i]
			res.PowerStation = &ps
			break
		}
	}
	return res, nil
}

// AreaPos 布局页提交的一个格子位置
type AreaPos struct {
	ID   uint `json:"id"`
	PosX int  `json:"posX"`
	PosY int  `json:"posY"`
}

// SaveAreaLayout 批量保存厂区布局。整表覆盖式写入，语义是「现在这套布局为准」。
func SaveAreaLayout(items []AreaPos) error {
	if len(items) == 0 {
		return nil
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			if it.ID == 0 {
				continue
			}
			if it.PosX < 0 || it.PosY < 0 {
				return fmt.Errorf("坐标不能为负数")
			}
			if err := tx.Model(&model.Area{}).Where("id = ?", it.ID).
				Updates(map[string]any{"pos_x": it.PosX, "pos_y": it.PosY}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
