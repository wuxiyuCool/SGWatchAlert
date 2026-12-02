package models

// BaselineMeta 基线元信息（阶段一：结构定义；阶段二：ADTK 参数与基线落库）。
type BaselineMeta struct {
	ID              string `json:"id" gorm:"primaryKey"`
	TenantId        string `json:"tenantId"`
	TagCode         string `json:"tagCode"`
	DeviceName      string `json:"deviceName"`
	DetectType      string `json:"detectType"` // threshold / adtk / pyod
	ADTKParam       string `json:"adtkParam" gorm:"adtkParam;serializer:json"`
	BaselineVersion int    `json:"baselineVersion"`
	UpdateAt        int64  `json:"updateAt"`
}

func (BaselineMeta) TableName() string { return "baseline_meta" }
