package model

type Application struct {
	BaseModel

	Name        string `gorm:"type:varchar(64);not null"`
	Description string `gorm:"type:varchar(255);not null"`
	APIKeyHash  string `gorm:"type:varchar(64);not null" json:"-"`
	Enabled     bool   `gorm:"not null"`
}

// 显式指定对应的数据库表名
func (Application) TableName() string {
	return "applications"
}
