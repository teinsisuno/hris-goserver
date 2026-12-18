package core

import (
	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/updater"

	"gorm.io/gorm"
)

// Deps is the shared dependency bundle handed to every module.
// It lives outside the router to keep module packages free of import cycles.
type Deps struct {
	DB      *gorm.DB
	Cfg     config.Config
	Auth    *auth.Manager
	Updater *updater.Service
}
