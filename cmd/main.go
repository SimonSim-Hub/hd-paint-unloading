package main

import (
	"github.com/kardianos/service"
	"iotedge-unloading/pkg/common/sInitApp"
	"iotedge-unloading/pkg/common/sSystemLog"
	"log"
	"os"
	"path/filepath"
)

// Define the program structure
type program struct{}

// Start method runs before the Run method and is called when the service starts.
func (p *program) Start(s service.Service) error {
	// Start should not block. Do the actual work async.
	go p.run()
	return nil
}

// Run method contains the main logic of the program.
func (p *program) run() {
	// Set the working directory to the executable's directory
	setWorkingDirectory()

	sSystemLog.InitSystemLog()
	sSystemLog.Infof("iotedge-honing-client 프로그램 초기화 시작")

	sInitApp.Init()
}

// Stop method is called when the service stops.
func (p *program) Stop(s service.Service) error {
	// Stop should not block. Return with a few seconds.
	sSystemLog.Infof("iotedge-honing-client 프로그램 종료")
	return nil
}

func main() {
	svcConfig := &service.Config{
		Name:        "IoTEdgeHoningClient",
		DisplayName: "IoT Edge Honing Client Service",
		Description: "Service for managing IoT Edge Honing Client program.",
	}

	prg := &program{}
	s, err := service.New(prg, svcConfig)
	if err != nil {
		log.Fatal(err)
	}

	// Logging
	logger, err := s.Logger(nil)
	if err != nil {
		log.Fatal(err)
	}

	if len(os.Args) > 1 {
		err := service.Control(s, os.Args[1])
		if err != nil {
			logger.Errorf("Valid actions: %q\n", service.ControlAction)
			log.Fatal(err)
		}
		return
	}

	err = s.Run()
	if err != nil {
		logger.Error(err)
	}
}

// setWorkingDirectory sets the current working directory to the directory of the executable.
func setWorkingDirectory() {
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("Failed to get executable path: %v", err)
	}
	dir := filepath.Dir(exePath)
	if err := os.Chdir(dir); err != nil {
		log.Fatalf("Failed to set working directory: %v", err)
	}
}
