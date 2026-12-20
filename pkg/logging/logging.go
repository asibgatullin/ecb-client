package logging

import (
	"github.com/evalphobia/logrus_sentry"
	"github.com/sirupsen/logrus"
	"os"
)

var e *logrus.Entry

type Logger struct {
	*logrus.Entry
}

func GetLogger() *Logger {
	return &Logger{e}
}

func (l *Logger) EnableSentry() {

	if os.Getenv("APP_ENV") == "prod" {
		hook, err := logrus_sentry.NewSentryHook(os.Getenv("SENTRY_HOOK"), []logrus.Level{
			logrus.PanicLevel,
			logrus.FatalLevel,
			logrus.ErrorLevel,
		})

		if err == nil {
			hook.StacktraceConfiguration.Enable = true
			e.Logger.Hooks.Add(hook)
		}
	}
}

func init() {
	l := logrus.New()

	l.SetReportCaller(true)
	l.SetOutput(os.Stdout)
	l.SetLevel(logrus.InfoLevel)

	e = logrus.NewEntry(l)
}
