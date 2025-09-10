package sSystemLog

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	log              *logrus.Logger     // 전역 로그 인스턴스
	configMutex      sync.Mutex         // 설정 파일 접근 동기화
	fileMutex        sync.Mutex         // 파일 출력 접근 동기화
	lumberjackLogger *lumberjack.Logger // 로그 회전용 lumberjack 인스턴스
	initialized      = false            // 초기화 여부 플래그
	logQueue         chan *logrus.Entry // 로그 처리용 큐
)

// SystemLogConfig 로그 설정 구조체
// config/common/systemLog.json 파일을 기준으로 매핑됨
type SystemLogConfig struct {
	Level            string `json:"level"`            // 로그 레벨 (info, debug 등)
	Path             string `json:"path"`             // 로그 파일 경로
	FileName         string `json:"fileName"`         // 로그 파일 이름
	Location         string `json:"location"`         // 시간대 정보
	MaxSize          int    `json:"maxSize"`          // 로그 파일 최대 크기 (MB)
	MaxBackups       int    `json:"maxBackups"`       // 백업 파일 최대 개수
	MaxAge           int    `json:"maxAge"`           // 로그 보관 기간 (일)
	Compress         bool   `json:"compress"`         // 백업 파일 압축 여부
	ThrottleDuration int    `json:"throttleDuration"` // 로그 출력 제한 시간
}

// 로그 출력 형식 지정용 커스텀 포매터
type customFormatter struct{}

// Format Format: 로그 출력 형식을 지정함 (시간, 레벨, 파일, 함수, 메시지)
func (f *customFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	timestamp := entry.Time.Format("2006-01-02 15:04:05")
	milliseconds := entry.Time.Nanosecond() / 1e6

	msg := fmt.Sprintf("[%s %03d] [%s] [%s:%d] [%s()] %s\n",
		timestamp, milliseconds, entry.Level.String(), entry.Data["file"], entry.Data["line"], entry.Data["function"], entry.Message)
	return []byte(msg), nil
}

// InitSystemLog 로그 시스템을 초기화함
func InitSystemLog() {
	if log == nil {
		log = logrus.New()
		log.Formatter = new(customFormatter)
		log.ReportCaller = false

		updateLogConfig()
		StartConfigMonitor(10 * time.Second)
		logQueue = make(chan *logrus.Entry, 1000)
		go processLogQueue()
		initialized = true
	}
}

// processLogQueue: 큐에 들어온 로그를 순차적으로 파일에 기록함
func processLogQueue() {
	formatter := log.Formatter
	for entry := range logQueue {
		serialized, err := formatter.Format(entry)
		if err != nil {
			Fmt("로그 항목의 형식을 지정하지 못했습니다.: %v\n", err)
			continue
		}
		if _, err := log.Out.Write(serialized); err != nil {
			Fmt("로그 항목을 쓰지 못했습니다.: %v\n", err)
		}
	}
}

// updateLogConfig: 설정 파일을 로드하고 로그 시스템에 반영
func updateLogConfig() {
	configMutex.Lock()
	defer configMutex.Unlock()

	cfg, err := loadLogConfig()
	if err != nil {
		Fmt("로그 설정 로드 오류: %v\n", err)
		return
	}
	applyLogConfig(cfg)
}

// applyLogConfig: 설정 정보를 기반으로 로그 출력을 설정함
func applyLogConfig(cfg *SystemLogConfig) {
	fileMutex.Lock()
	defer fileMutex.Unlock()

	level, err := logrus.ParseLevel(cfg.Level)
	if err != nil {
		Fmt("잘못된 로그 레벨: %v\n", err)
		return
	}
	log.SetLevel(level)

	_, err = time.LoadLocation(cfg.Location)
	if err != nil {
		Fmt("시간대 로드 실패: %v, 기본 시간대를 사용합니다\n", err)
	}

	logDir := filepath.Join(".", cfg.Path)
	if err := os.MkdirAll(logDir, 0755); err != nil {
		Fmt("로그 디렉토리 생성 실패: %v\n", err)
		return
	}

	logFilePath := filepath.Join(logDir, cfg.FileName)

	if lumberjackLogger == nil {
		lumberjackLogger = &lumberjack.Logger{
			Filename:   logFilePath,
			MaxSize:    cfg.MaxSize,
			MaxBackups: cfg.MaxBackups,
			MaxAge:     cfg.MaxAge,
			Compress:   cfg.Compress,
		}
		log.SetOutput(lumberjackLogger)
	} else {
		lumberjackLogger.Filename = logFilePath
		lumberjackLogger.MaxSize = cfg.MaxSize
		lumberjackLogger.MaxBackups = cfg.MaxBackups
		lumberjackLogger.MaxAge = cfg.MaxAge
		lumberjackLogger.Compress = cfg.Compress
		log.SetOutput(lumberjackLogger)
	}
}

// StartConfigMonitor 주기적으로 로그 설정을 재적용함
func StartConfigMonitor(updateInterval time.Duration) {
	ticker := time.NewTicker(updateInterval)
	go func() {
		for range ticker.C {
			updateLogConfig()
		}
	}()
}

// loadLogConfig: JSON 파일로부터 로그 설정을 읽어옴
func loadLogConfig() (*SystemLogConfig, error) {
	var config SystemLogConfig
	data, err := ioutil.ReadFile("config/common/systemLog.json")
	if err != nil {
		return nil, fmt.Errorf("설정 파일 읽기 실패: %v", err)
	}
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("JSON 파싱 실패: %v", err)
	}
	return &config, nil
}

// logWithCaller: 로그 호출 위치(파일, 라인, 함수)를 포함하여 로그 출력
func logWithCaller(skip int, level logrus.Level, format string, args ...interface{}) {
	pc, file, line, ok := runtime.Caller(skip)
	if !ok {
		file = "???"
		line = 0
	}
	function := runtime.FuncForPC(pc).Name()
	if ind := strings.LastIndex(function, "/"); ind != -1 {
		function = function[ind+1:]
	}
	if dot := strings.LastIndex(function, "."); dot != -1 {
		function = function[dot+1:]
	}

	entry := log.WithFields(logrus.Fields{
		"file":     file,
		"line":     line,
		"function": function,
	})
	formattedMessage := fmt.Sprintf(format, args...)
	entry.Log(level, formattedMessage)
}

// Infof 정보 로그 출력
func Infof(format string, args ...interface{}) {
	logWithCaller(2, logrus.InfoLevel, format, args...)
}

// Warnf 경고 로그 출력
func Warnf(format string, args ...interface{}) {
	logWithCaller(2, logrus.WarnLevel, format, args...)
}

// Debugf 디버그 로그 출력
func Debugf(format string, args ...interface{}) {
	logWithCaller(2, logrus.DebugLevel, format, args...)
}

// Errorf 에러 로그 출력
func Errorf(format string, args ...interface{}) {
	logWithCaller(2, logrus.ErrorLevel, format, args...)
}

// FatalF 치명적 에러 로그 출력
func FatalF(format string, args ...interface{}) {
	logWithCaller(2, logrus.FatalLevel, format, args...)
}

// Fmt 포맷 출력 + 호출 위치 정보 포함
func Fmt(format string, args ...interface{}) {
	now := time.Now()
	timestamp := now.Format("2006-01-02 15:04:05")
	milliseconds := now.Nanosecond() / 1e6

	pc, file, line, ok := runtime.Caller(1)
	if !ok {
		file = "???"
		line = 0
	}

	function := runtime.FuncForPC(pc).Name()
	function = function[strings.LastIndex(function, ".")+1:]

	logMessage := fmt.Sprintf("[%s %03d] [%s:%d] [%s()] ", timestamp, milliseconds, file, line, function) + fmt.Sprintf(format, args...)
	fmt.Printf(logMessage + "\n")
}
