package logger

import (
	"github.com/sirupsen/logrus"
)

var Logger *logrus.Logger

func Init(logLevel string) {
	Logger = logrus.New()

	level, err := logrus.ParseLevel(logLevel)
	if err != nil {
		Logger.Fatalf("Invalid log level: %v", err)
	}
	Logger.SetLevel(level)
}
