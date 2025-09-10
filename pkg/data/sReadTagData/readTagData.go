package sReadTagData

import (
	"iotedge-unloading/pkg/common/sConfig"
	"iotedge-unloading/pkg/common/sSystemLog"
	"iotedge-unloading/pkg/communication/sMcProtocol"
	"iotedge-unloading/pkg/communication/sModbus"
	"time"
)

// InitReadTagData 모니터링 시스템을 초기화하고 설정된 간격에 따라 네트워크에서 데이터를 읽습니다.
func InitReadTagData() {
	sSystemLog.Infof("▶️ 모니터링 시스템 초기화를 시작합니다.")

	// ✅ 디바이스 설정 로드
	devices, err := sConfig.ReadDevicesConfig(sConfig.ConfigPaths["devices"])
	if err != nil {
		sSystemLog.Errorf("❌ 디바이스 설정 로드에 실패했습니다: %v", err)
		return
	}
	sSystemLog.Infof("📥 디바이스 설정 로드 완료: 총 %d개", len(devices))

	// ✅ 네트워크 설정 로드
	networks, err := sConfig.ReadNetworksConfig(sConfig.ConfigPaths["networks"])
	if err != nil {
		sSystemLog.Errorf("❌ 네트워크 설정 로드에 실패했습니다: %v", err)
		return
	}
	sSystemLog.Infof("📡 네트워크 설정 로드 완료: 총 %d개", len(networks))

	// ✅ 활성화된 디바이스에 대한 네트워크 필터링 및 모니터링 시작
	for _, device := range devices {
		if device.Enabled {
			sSystemLog.Infof("🔍 활성 디바이스 감지됨: %s (%s)", device.Name, device.Code)

			for _, network := range networks {
				switch net := network.(type) {
				case *sConfig.ModbusTCPNetwork:
					if net.ParentCode == device.Code {
						sSystemLog.Infof("🔄 ModbusTCP 네트워크 모니터링 시작: %s (%s)", net.Name, net.Code)
						go monitorModbusTCPSettings(net)
					}
				case *sConfig.OPCUANetwork:
					if net.ParentCode == device.Code {
						sSystemLog.Infof("🧭 OPC UA 네트워크 모니터링 시작: %s (%s)", net.Name, net.Code)
						go monitorOPCUASettings(net)
					}
				case *sConfig.MCProtocolNetwork:
					if net.ParentCode == device.Code {
						sSystemLog.Infof("⚙️ MCProtocol 네트워크 모니터링 시작: %s (%s)", net.Name, net.Code)
						go monitorMCProtocolSettings(net)
					}
				default:
					sSystemLog.Warnf("⚠️ 알 수 없는 네트워크 유형: 디바이스=%s, 네트워크=%#v", device.Code, network)
				}
			}
		}
	}

	sSystemLog.Infof("✅ 모니터링 시스템 초기화가 완료되었습니다.")
}

// monitorModbusTCPSettings 함수는 Modbus TCP 네트워크의 태그 데이터를 주기적으로 읽어 처리합니다.
func monitorModbusTCPSettings(network *sConfig.ModbusTCPNetwork) {
	sSystemLog.Infof("🟢 [%s] Modbus 네트워크 모니터링을 시작합니다. (IP: %s:%d, Interval: %dms)", network.Code, network.IP, network.Port, network.Interval)

	// 🔄 초기 연결 시도 (연결 실패 시 재시도 루프)
	for {
		_, err := sModbus.InitModbusClient(network)
		if err == nil {
			sSystemLog.Infof("✅ [%s] Modbus 클라이언트 초기화 성공", network.Code)
			break
		}

		sSystemLog.Errorf("❌ [%s] Modbus TCP 클라이언트 초기화 실패, 재시도 예정: %v", network.Code, err)
		time.Sleep(2 * time.Second)
	}

	// ⏱️ 주기 설정
	ticker := time.NewTicker(time.Duration(network.Interval) * time.Millisecond)
	defer ticker.Stop()

	// 📥 전체 태그 목록 로딩
	tags, err := sConfig.ReadTagsConfig()
	if err != nil {
		sSystemLog.Errorf("❌ [%s] 태그 정보 로드 실패: %v", network.Code, err)
		return
	}

	// 🧪 해당 네트워크에 속한 태그 필터링
	modbusTags := filterTagsByNetworkCode(tags, network.Code)
	sSystemLog.Infof("📦 [%s] 필터링된 Modbus 태그 수: %d개", network.Code, len(modbusTags))

	// 🌀 주기적 태그 데이터 읽기
	for range ticker.C {
		sSystemLog.Debugf("🔁 [%s] 주기적 Modbus 태그 읽기 실행", network.Code)
		err := sModbus.ReadAndProcessModbusData(modbusTags, network.Code)
		if err != nil {
			sSystemLog.Errorf("⚠️ [%s] Modbus 데이터 처리 중 오류 발생: %v", network.Code, err)
		}
	}
}

// monitorOPCUASettings 함수는 OPC UA 네트워크의 태그 데이터를 주기적으로 감시합니다.
func monitorOPCUASettings(network *sConfig.OPCUANetwork) {
	// 네트워크가 비활성화되어 있으면 로깅 후 즉시 종료
	if !network.RestApiUseYN {
		sSystemLog.Infof("⛔ [%s] OPC UA 네트워크 비활성화됨 (Name: %s)", network.Code, network.Name)
		return
	}

	// 시작 로그
	sSystemLog.Infof("🟢 [%s] OPC UA 네트워크 모니터링 시작 - IP: %s:%d, Interval: %dms", network.Code, network.IP, network.Port, network.Interval)

	// 주기 타이머 설정
	ticker := time.NewTicker(time.Duration(network.Interval) * time.Millisecond)
	defer ticker.Stop()

	// 태그 정보 로드
	tags, err := sConfig.ReadTagsConfig()
	if err != nil {
		sSystemLog.Errorf("❌ [%s] 태그 로드 실패: %v", network.Code, err)
		return
	}

	// 주기적으로 태그 확인
	for range ticker.C {
		sSystemLog.Debugf("🔁 [%s] OPC UA 태그 확인 시작", network.Code)

		tagCount := 0
		for _, tag := range tags {
			if tag.ParentCode == network.Code {
				tagCount++

				// 필요 시 주석 해제
				// sSystemLog.Debugf("📡 [%s] 태그: 이름=%s, 코드=%s, 주소=%s, 타입=%s", network.Code, tag.Name, tag.Code, tag.Address, tag.Type)
			}
		}

		sSystemLog.Debugf("📦 [%s] 감시된 OPC UA 태그 수: %d개", network.Code, tagCount)
	}
}

// monitorMCProtocolSettings 함수는 MC Protocol 네트워크의 태그 데이터를 주기적으로 읽습니다.
func monitorMCProtocolSettings(network *sConfig.MCProtocolNetwork) {
	sSystemLog.Infof("🟢 [%s] MC Protocol 모니터링 시작 - IP: %s:%d, Interval: %dms",
		network.Code, network.IP, network.Port, network.Interval)

	// MC Protocol 클라이언트 초기화
	client, err := sMcProtocol.InitMCProtocolClient(network)
	if err != nil {
		sSystemLog.Errorf("❌ [%s] MC Protocol 클라이언트 초기화 실패: %v", network.Code, err)
		return
	}

	// 주기 타이머 설정
	ticker := time.NewTicker(time.Duration(network.Interval) * time.Millisecond)
	defer ticker.Stop()

	// 태그 로드
	tags, err := sConfig.ReadTagsConfig()
	if err != nil {
		sSystemLog.Errorf("❌ [%s] 태그 정보 로드 실패: %v", network.Code, err)
		return
	}

	// MC Protocol 대상 태그 필터링
	mcTags := filterTagsByNetworkCode(tags, network.Code)
	sSystemLog.Infof("📦 [%s] MC Protocol 태그 로딩 완료 (%d개)", network.Code, len(mcTags))

	// 주기적 감시
	for range ticker.C {
		sSystemLog.Debugf("🔁 [%s] MC Protocol 태그 읽기 시작", network.Code)

		if err := sMcProtocol.ReadAndProcessMCProtocolBlocks(client, mcTags, network.Code); err != nil {
			sSystemLog.Errorf("❌ [%s] MC Protocol 태그 처리 실패: %v", network.Code, err)
		} else {
			sSystemLog.Debugf("✅ [%s] MC Protocol 태그 처리 성공", network.Code)
		}
	}
}

// filterTagsByNetworkCode 함수는 주어진 네트워크 코드에 해당하는 태그만 필터링하여 반환합니다.
// 네트워크 모니터링용 태그 선별 시 사용됩니다.
func filterTagsByNetworkCode(tags []sConfig.Tag, networkCode string) []sConfig.Tag {
	var filteredTags []sConfig.Tag

	for _, tag := range tags {
		if tag.ParentCode == networkCode {
			filteredTags = append(filteredTags, tag)
		}
	}

	// 로그: 필터링 결과 확인 (Debug 레벨로 출력)
	sSystemLog.Debugf("🔍 필터링된 태그 수: %d개 (네트워크 코드=%s)", len(filteredTags), networkCode)

	return filteredTags
}
