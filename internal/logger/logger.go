package logger

import (
	"fmt"

	"go.uber.org/zap"
)

// NewLogger возвращает логгер из стороннего пакета zap
func NewLogger(appENV string) (*zap.SugaredLogger, error) {
	var cfg zap.Config
	if appENV == "production" {
		cfg = zap.NewProductionConfig()
	} else {
		cfg = zap.NewDevelopmentConfig()
	}

	logger, err := cfg.Build()
	if err != nil {
		return nil, fmt.Errorf("build logger: %w", err)
	}

	return logger.Sugar(), nil
}
