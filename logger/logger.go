package logger

import (
	"github.com/sirupsen/logrus"
)

// L is the package logger instance
var L *logrus.Logger

func Init(logLevel string) {
	L = logrus.New()

	level, err := logrus.ParseLevel(logLevel)
	if err != nil {
		L.Fatalf("invalid log level: %v", err)
	}
	L.SetLevel(level)
}
