package logger

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"fmt"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/pkgerrors"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	globalLogger zerolog.Logger
	once         sync.Once
	logFile      *lumberjack.Logger
)

type Logger struct {
	*zerolog.Logger
}

type LogHook func(level string, message string)

func Init(cfg LoggerConfig, hook LogHook) *Logger {
	once.Do(func() {
		zerolog.ErrorStackMarshaler = pkgerrors.MarshalStack
		zerolog.TimeFieldFormat = time.RFC3339
		
		var output io.Writer = zerolog.ConsoleWriter{
			Out:        os.Stdout,
			TimeFormat: time.RFC3339,
			NoColor:    true,
			FormatLevel: func(i interface{}) string {
				return strings.ToUpper(fmt.Sprintf("%-6s", i))
			},
			FormatMessage: func(i interface{}) string {
				return fmt.Sprintf("%s", i)
			},
			FormatFieldName: func(i interface{}) string {
				return fmt.Sprintf("%s:", i)
			},
			FormatFieldValue: func(i interface{}) string {
				return fmt.Sprintf("%s", i)
			},
		}
		
		// File logging with rotation
		if cfg.File != "" {
			logFile = &lumberjack.Logger{
				Filename:   cfg.File,
				MaxSize:    cfg.MaxSizeMB,
				MaxBackups: cfg.MaxBackups,
				MaxAge:     30,
				Compress:   cfg.Compress,
				LocalTime:  true,
			}
			
			// Ensure log directory exists
			os.MkdirAll(filepath.Dir(cfg.File), 0755)
			
			// Use plain JSON writer for file to preserve UTF-8 Vietnamese characters.
			// File writer goes FIRST: with -H=windowsgui os.Stdout is an invalid
			// handle, and MultiWriter aborts on the first error, which previously
			// blocked the file from ever receiving log entries.
			output = io.MultiWriter(logFile, output)
		}
		
		level, err := zerolog.ParseLevel(cfg.Level)
		if err != nil {
			level = zerolog.InfoLevel
		}
		
		logger := zerolog.New(output).Level(level).With().
			Timestamp().
			Str("service", "autoclick").
			Logger()
		
		// Add hook if provided
		if hook != nil {
			logger = logger.Hook(&logHook{hook: hook})
		}
		
		globalLogger = logger
	})
	
	logger := globalLogger.With().Logger()
	return &Logger{Logger: &logger}
}

type logHook struct {
	hook LogHook
}

func (h *logHook) Run(e *zerolog.Event, level zerolog.Level, msg string) {
	if h.hook != nil {
		h.hook(level.String(), msg)
	}
}

func Get() *Logger {
	if globalLogger.GetLevel() == zerolog.Disabled {
		logger := zerolog.New(os.Stdout).With().Timestamp().Logger()
		return &Logger{Logger: &logger}
	}
	logger := globalLogger.With().Logger()
	return &Logger{Logger: &logger}
}

func (l *Logger) WithComponent(component string) *Logger {
	logger := l.Logger.With().Str("component", component).Logger()
	return &Logger{Logger: &logger}
}

func (l *Logger) WithAction(action string) *Logger {
	logger := l.Logger.With().Str("action", action).Logger()
	return &Logger{Logger: &logger}
}

func (l *Logger) WithAffiliate(url string, index int) *Logger {
	logger := l.Logger.With().
		Str("affiliate_url", url).
		Int("affiliate_index", index).
		Logger()
	return &Logger{Logger: &logger}
}

func (l *Logger) WithProduct(url string) *Logger {
	logger := l.Logger.With().Str("product_url", url).Logger()
	return &Logger{Logger: &logger}
}

func (l *Logger) WithCycle(cycle int) *Logger {
	logger := l.Logger.With().Int("cycle", cycle).Logger()
	return &Logger{Logger: &logger}
}

type LoggerConfig struct {
	Level      string
	File       string
	MaxSizeMB  int
	MaxBackups int
	Compress   bool
}

func DefaultLoggerConfig() LoggerConfig {
	return LoggerConfig{
		Level:      "info",
		File:       "./logs/autoclick.log",
		MaxSizeMB:  10,
		MaxBackups: 30,
		Compress:   true,
	}
}

func Sync() {
	if logFile != nil {
		logFile.Close()
	}
}