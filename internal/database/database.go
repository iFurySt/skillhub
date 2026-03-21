package database

import (
	"fmt"

	"github.com/ifuryst/skillhub/internal/domain"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func Open(driverName, dsn string) (*gorm.DB, error) {
	var dialector gorm.Dialector

	switch driverName {
	case "postgres":
		dialector = postgres.Open(dsn)
	case "mysql":
		dialector = mysql.Open(dsn)
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", driverName)
	}

	db, err := gorm.Open(dialector, &gorm.Config{})
	if err != nil {
		return nil, err
	}

	if err := db.AutoMigrate(&domain.Skill{}, &domain.Tag{}, &domain.SkillTag{}); err != nil {
		return nil, err
	}

	return db, nil
}
