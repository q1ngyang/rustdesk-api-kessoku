package logger

import (
	"io"
	"os"
	"sync"

	nested "github.com/antonfisher/nested-logrus-formatter"
	log "github.com/sirupsen/logrus"
	"gopkg.in/natefinch/lumberjack.v2"
)

const (
	DebugMode   = "debug"
	ReleaseMode = "release"
)

type Config struct {
	Path         string
	Level        string
	ReportCaller bool
	MaxSizeMB    int
	MaxBackups   int
	MaxAgeDays   int
	Compress     bool
	LocalTime    bool
}

func New(c *Config) *log.Logger {
	log.SetFormatter(&nested.Formatter{
		// HideKeys:        true,
		TimestampFormat: "[2006-01-02 15:04:05]",
		NoColors:        true,
		NoFieldsColors:  true,
		//FieldsOrder:     []string{"name", "age"},
	})

	Apply(*c)
	return log.StandardLogger()
}

// Unset retention limits must not opt deployments into unbounded logging.
func fileLogger(c Config) *lumberjack.Logger {
	probe, err := os.OpenFile(c.Path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		panic("open log file fail!")
	}
	_ = probe.Close()
	return rotation(c)
}

func rotation(c Config) *lumberjack.Logger {
	maxSize := c.MaxSizeMB
	if maxSize <= 0 {
		maxSize = 20
	}
	maxBackups := c.MaxBackups
	if maxBackups <= 0 {
		maxBackups = 5
	}
	maxAge := c.MaxAgeDays
	if maxAge <= 0 {
		maxAge = 14
	}
	return &lumberjack.Logger{Filename: c.Path, MaxSize: maxSize, MaxBackups: maxBackups, MaxAge: maxAge, Compress: c.Compress, LocalTime: c.LocalTime}
}

var outputMu sync.Mutex
var currentFile *lumberjack.Logger
var lastConfig Config

func Apply(c Config) {
	outputMu.Lock()
	defer outputMu.Unlock()
	if lastConfig == c && c != (Config{}) {
		return
	}
	var out io.Writer = os.Stdout
	var next *lumberjack.Logger
	if c.Path != "" {
		next = rotation(c)
		out = io.MultiWriter(next, os.Stdout)
	}
	log.SetOutput(out)
	log.SetReportCaller(c.ReportCaller)
	level, err := log.ParseLevel(c.Level)
	if err != nil {
		level = log.DebugLevel
	}
	log.SetLevel(level)
	if currentFile != nil {
		_ = currentFile.Close()
	}
	currentFile = next
	lastConfig = c
}
