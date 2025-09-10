package sServerInterface

import (
	"fmt"
	"iotedge-airblowing/pkg/common/sSystemLog"
	"os/exec"
	"strings"
	"sync"
)

var (
	configMutex sync.RWMutex
)

// RestartService 서비스 이름을 받아 OS에 맞게 서비스를 재시작합니다.
func RestartService(serviceName string) {
	var cmd *exec.Cmd

	if strings.Contains(strings.ToLower(serviceName), ".exe") {
		// 윈도우 시스템 예상
		cmd = exec.Command("cmd", "/C", "net", "stop", serviceName, "&", "net", "start", serviceName)
	} else {
		// 리눅스 시스템 예상
		cmd = exec.Command("bash", "-c", fmt.Sprintf("sudo systemctl restart %s", serviceName))
	}

	if output, err := cmd.CombinedOutput(); err != nil {
		sSystemLog.Errorf("서비스 %s 재시작 중 오류 발생: %v, 출력: %s", serviceName, err, string(output))
	} else {
		sSystemLog.Infof("서비스 %s를 성공적으로 재시작하였습니다.", serviceName)
	}
}
