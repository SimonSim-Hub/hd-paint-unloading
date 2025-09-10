package sConfig

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"iotedge-unloading/pkg/common/sSystemLog"
	"net"
)

var (
	ConfigPaths = map[string]string{
		"site":         "config/common/site.json",
		"devices":      "config/communication/common/devices.json",
		"networks":     "config/communication/common/networks.json",
		"tags":         "config/communication/common/tags.json",
		"alarm":        "config/system/alarm/alarm.json",
		"loggerMaster": "config/system/dataLogger/loggerMaster.json",
		"loggerList":   "config/system/dataLogger/loggerList.json",
		"sSystemLog":   "config/systemLog.json",
	}
)

type SiteConfig struct {
	Name         string `json:"name"`
	Code         string `json:"code"`
	ServiceName  string `json:"serviceName"`
	RestApiURL   string `json:"restApiURL"`
	RestApiUseYN bool   `json:"restApiUseYN"`
	MqttUrl      string `json:"mqttUrl"`
	MqttInterval int    `json:"mqttInterval"`
	MqttUseYN    bool   `json:"mqttUseYN"`
}

type Device struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Enabled bool   `json:"enabled"`
}

type Network interface{}

type ModbusTCPNetwork struct {
	Name         string `json:"name"`
	Code         string `json:"code"`
	ParentCode   string `json:"parentCode"`
	Type         string `json:"type"`
	IP           string `json:"ip"`
	Port         int    `json:"port"`
	MqttUrl      string `json:"mqttUrl"`
	MqttInterval int    `json:"mqttInterval"`
	MqttUseYN    bool   `json:"mqttUseYN"`
	RestApiURL   string `json:"restApiURL"`
	RestApiUseYN bool   `json:"restApiUseYN"`
	SlaveID      int    `json:"slaveId"`
	Interval     int    `json:"interval"`
	Timeout      int    `json:"timeOut"`
}

type OPCUANetwork struct {
	Name         string `json:"name"`
	Code         string `json:"code"`
	ParentCode   string `json:"parentCode"`
	Type         string `json:"type"`
	IP           string `json:"ip"`
	Port         int    `json:"port"`
	MqttUrl      string `json:"mqttUrl"`
	MqttInterval int    `json:"mqttInterval"`
	MqttUseYN    bool   `json:"mqttUseYN"`
	RestApiURL   string `json:"restApiURL"`
	RestApiUseYN bool   `json:"restApiUseYN"`
	Interval     int    `json:"interval"`
	Timeout      int    `json:"timeOut"`
}

type MCProtocolNetwork struct {
	Name              string `json:"name"`
	Code              string `json:"code"`
	ParentCode        string `json:"parentCode"`
	Type              string `json:"type"`
	IP                string `json:"ip"`
	Port              int    `json:"port"`
	NetworkNumber     string `json:"networkNumber"`     // 네트워크 번호 추가
	PCNumber          string `json:"pcNumber"`          // PC 번호 추가
	UnitIONumber      string `json:"unitIONumber"`      // 유닛 IO 번호 추가
	UnitStationNumber string `json:"unitStationNumber"` // 유닛 스테이션 번호 추가
	MqttUrl           string `json:"mqttUrl"`
	MqttInterval      int    `json:"mqttInterval"`
	MqttUseYN         bool   `json:"mqttUseYN"`
	RestApiURL        string `json:"restApiURL"`
	RestApiUseYN      bool   `json:"restApiUseYN"`
	Interval          int    `json:"interval"`
	Timeout           int    `json:"timeOut"`
}

type Tag struct {
	Name       string  `json:"name"`
	Code       string  `json:"code"`
	ParentCode string  `json:"parentCode"`
	Address    string  `json:"address"`
	Type       string  `json:"type"`
	Length     int16   `json:"length"`
	Scaling    bool    `json:"scaling"`
	Scale      float64 `json:"scale"`
	Offset     float64 `json:"offset"`
	ByteSwap   bool    `json:"byteSwap"`
}

// Alarm 구조체 정의
type Alarm struct {
	ParentCode string  `json:"parentCode"`
	Type       string  `json:"type"`
	Value      float64 `json:"value"`
}

type LoggerMaster struct {
	Name     string `json:"name"`
	Code     string `json:"code"`
	Mode     string `json:"mode"`
	Interval int64  `json:"interval"`
	Type     string `json:"type"`
	Table    string `json:"table"`
	Server   string `json:"server"`
	Port     string `json:"port"`
	Database string `json:"database"`
	SSLMode  string `json:"sslMode"`
	ID       string `json:"id"`
	Password string `json:"password"`
	Enabled  bool   `json:"enabled"`
}

type LoggerList struct {
	Code       string `json:"code"`
	ParentCode string `json:"parentCode"`
	TagCode    string `json:"tagCode"`
	AlarmUseYN bool   `json:"alarmUseYN"`
	AlarmType  string `json:"alarmType"`
}

// ReadSiteConfig 함수는 사이트 기본 설정 파일을 읽고 파싱하여 SiteConfig 구조체를 반환합니다.
// 주로 서비스 이름, 사이트 코드, MQTT/REST 설정 등을 로딩할 때 사용됩니다.
func ReadSiteConfig() (*SiteConfig, error) {
	filePath := ConfigPaths["site"]

	// ✅ 파일 읽기 시도
	fileData, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ [SiteConfig] 설정 파일 읽기 실패 (경로: %s): %v", filePath, err)
		return nil, err
	}

	var siteConfig SiteConfig

	// ✅ JSON → 구조체 언마샬
	err = json.Unmarshal(fileData, &siteConfig)
	if err != nil {
		sSystemLog.Errorf("❌ [SiteConfig] JSON 언마샬링 실패: %v", err)
		return nil, err
	}

	// ✅ 로딩 성공 로그
	sSystemLog.Infof("✅ [SiteConfig] 사이트 설정 로딩 완료: 코드=%s, 서비스명=%s", siteConfig.Code, siteConfig.ServiceName)

	return &siteConfig, nil
}

// ReadDevicesConfig 함수는 디바이스 설정 파일을 읽고 Device 구조체 배열로 반환합니다.
// 각 디바이스는 이름, 코드, 활성화 여부를 포함하며, JSON 파일 기반으로 로드됩니다.
func ReadDevicesConfig(filePath string) ([]Device, error) {
	var devices []Device

	// ✅ 디바이스 설정 파일 읽기 시도
	bytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ [DeviceConfig] 장치 설정 파일 읽기 실패 (경로: %s): %v", filePath, err)
		return nil, err
	}

	// ✅ JSON → 구조체 변환 시도
	err = json.Unmarshal(bytes, &devices)
	if err != nil {
		sSystemLog.Errorf("❌ [DeviceConfig] JSON 언마샬링 실패: %v", err)
		return nil, err
	}

	// ✅ 정상 로딩 로그
	sSystemLog.Infof("✅ [DeviceConfig] 장치 설정 로딩 완료: 총 %d개 디바이스", len(devices))

	return devices, nil
}

// ReadNetworksConfig 함수는 네트워크 설정 JSON 파일을 읽고, 각 네트워크 타입에 따라 적절한 구조체로 파싱합니다.
// 반환값은 인터페이스 슬라이스([]Network)로, 다양한 네트워크 타입을 포함할 수 있습니다.
func ReadNetworksConfig(filePath string) ([]Network, error) {
	// ✅ 파일 읽기 시도
	bytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ [NetworkConfig] 네트워크 설정 파일 읽기 실패 (경로: %s): %v", filePath, err)
		return nil, err
	}

	// ✅ JSON 파싱 (임시 map 형태로)
	var rawNetworks []map[string]interface{}
	if err := json.Unmarshal(bytes, &rawNetworks); err != nil {
		sSystemLog.Errorf("❌ [NetworkConfig] 네트워크 설정 JSON 언마샬링 실패: %v", err)
		return nil, err
	}

	var networks []Network
	// ✅ 각 네트워크 항목 처리
	for idx, rawNetwork := range rawNetworks {
		networkType, ok := rawNetwork["type"].(string)
		if !ok {
			sSystemLog.Errorf("⚠️ [NetworkConfig] %d번째 네트워크 항목의 'type' 필드가 존재하지 않거나 문자열 아님", idx)
			continue
		}

		var network Network
		switch networkType {
		case "ModbusTCP":
			network = &ModbusTCPNetwork{}
		case "OPCUA":
			network = &OPCUANetwork{}
		case "MCProtocol":
			network = &MCProtocolNetwork{}
		default:
			sSystemLog.Warnf("⚠️ [NetworkConfig] 지원하지 않는 네트워크 유형: %s", networkType)
			continue
		}

		if err := json.Unmarshal(toJSON(rawNetwork), &network); err != nil {
			sSystemLog.Errorf("❌ [NetworkConfig] %s 네트워크 언마샬링 실패: %v", networkType, err)
			continue
		}

		networks = append(networks, network)
	}

	sSystemLog.Infof("✅ [NetworkConfig] 총 %d개의 네트워크 설정이 성공적으로 로드됨", len(networks))
	return networks, nil
}

// ReadTagsConfig 함수는 설정 파일에서 태그 정보를 읽어와 []Tag 구조체 슬라이스로 반환합니다.
// 태그는 센서나 디바이스의 데이터 포인트를 정의합니다.
func ReadTagsConfig() ([]Tag, error) {
	filePath := ConfigPaths["tags"]

	// ✅ 설정 파일 읽기
	bytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ [TagConfig] 태그 설정 파일 읽기 실패 (경로: %s): %v", filePath, err)
		return nil, err
	}

	// ✅ JSON → 구조체 언마샬링
	var tags []Tag
	err = json.Unmarshal(bytes, &tags)
	if err != nil {
		sSystemLog.Errorf("❌ [TagConfig] 태그 설정 JSON 언마샬링 실패 (파일: %s): %v", filePath, err)
		return nil, err
	}

	sSystemLog.Infof("✅ [TagConfig] 태그 설정 로드 완료 (총 %d개)", len(tags))
	return tags, nil
}

// GetNetworkByCode 함수는 주어진 네트워크 코드(code)에 해당하는 네트워크 구조체를 반환합니다.
// 지원되는 네트워크 타입: ModbusTCP, OPCUA, MCProtocol
func GetNetworkByCode(code string) (Network, bool) {
	sSystemLog.Debugf("🔍 네트워크 코드 조회 시도: %s", code)

	// 네트워크 설정 로딩
	networks, err := ReadNetworksConfig(ConfigPaths["networks"])
	if err != nil {
		sSystemLog.Errorf("❌ 네트워크 설정 파일 로딩 실패: %v", err)
		return nil, false
	}

	// 네트워크 코드 일치 항목 탐색
	for _, network := range networks {
		switch net := network.(type) {
		case *ModbusTCPNetwork:
			if net.Code == code {
				sSystemLog.Debugf("✅ ModbusTCP 네트워크 조회 성공: %s (%s:%d)", net.Code, net.IP, net.Port)
				return net, true
			}
		case *OPCUANetwork:
			if net.Code == code {
				sSystemLog.Debugf("✅ OPCUA 네트워크 조회 성공: %s (%s:%d)", net.Code, net.IP, net.Port)
				return net, true
			}
		case *MCProtocolNetwork:
			if net.Code == code {
				sSystemLog.Debugf("✅ MCProtocol 네트워크 조회 성공: %s (%s:%d)", net.Code, net.IP, net.Port)
				return net, true
			}
		}
	}

	// 일치하는 네트워크 없음
	sSystemLog.Warnf("⚠️ 네트워크 코드 조회 실패: %s (해당 코드 없음)", code)
	return nil, false
}

// GetTagStructByCode 함수는 지정된 태그 코드(tagCode)에 해당하는 태그 정보를 태그 설정 파일에서 조회합니다.
// 조회에 성공하면 해당 Tag 객체와 true 반환, 실패 시 빈 Tag와 false 반환
func GetTagStructByCode(filePath, tagCode string) (Tag, bool) {
	sSystemLog.Debugf("🔍 태그 조회 시작: 코드=%s", tagCode)

	// 태그 설정 파일 읽기
	tags, err := ReadTagsConfig()
	if err != nil {
		sSystemLog.Errorf("❌ 태그 설정 파일 읽기 실패 (%s): %v", filePath, err)
		return Tag{}, false
	}

	// 태그 코드 검색
	for _, tag := range tags {
		if tag.Code == tagCode {
			sSystemLog.Debugf("✅ 태그 조회 성공: 코드=%s, 이름=%s, 주소=%s", tag.Code, tag.Name, tag.Address)
			return tag, true
		}
	}

	// 태그 코드 미일치
	sSystemLog.Warnf("⚠️ 태그 코드 조회 실패: %s (일치 항목 없음)", tagCode)
	return Tag{}, false
}

// ReadAlarmConfig 함수는 알람 설정 파일을 읽고 알람 리스트를 반환합니다.
// 성공 시 []Alarm 및 nil 반환, 실패 시 nil과 에러 반환
func ReadAlarmConfig() ([]Alarm, error) {
	filePath := ConfigPaths["alarm"]
	sSystemLog.Debugf("📥 알람 설정 파일 읽기 시작: %s", filePath)

	// 파일 읽기 시도
	bytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ 알람 설정 파일 읽기 실패 (%s): %v", filePath, err)
		return nil, err
	}

	// JSON 파싱
	var alarms []Alarm
	err = json.Unmarshal(bytes, &alarms)
	if err != nil {
		sSystemLog.Errorf("❌ 알람 설정 JSON 언마샬링 실패: %v", err)
		return nil, err
	}

	sSystemLog.Infof("✅ 알람 설정 로딩 성공: 총 %d개 항목", len(alarms))
	return alarms, nil
}

// WriteAlarmConfig 함수는 알람 설정 내용을 지정된 파일에 저장합니다.
// 실패 시 에러 반환, 성공 시 nil 반환
func WriteAlarmConfig(alarms []Alarm) error {
	filePath := ConfigPaths["alarm"]
	sSystemLog.Debugf("💾 알람 설정 저장 시작: 파일 경로 = %s, 항목 수 = %d", filePath, len(alarms))

	// JSON 마샬링
	data, err := json.MarshalIndent(alarms, "", "  ")
	if err != nil {
		sSystemLog.Errorf("❌ 알람 설정 JSON 마샬링 실패: %v", err)
		return err
	}

	// 파일에 쓰기 시도
	err = ioutil.WriteFile(filePath, data, 0644)
	if err != nil {
		sSystemLog.Errorf("❌ 알람 설정 파일 쓰기 실패 (%s): %v", filePath, err)
		return err
	}

	sSystemLog.Infof("✅ 알람 설정 저장 완료: 파일=%s, 항목 수=%d", filePath, len(alarms))
	return nil
}

// GetAlarmsByParentCode 함수는 주어진 parentCode에 해당하는 알람 목록을 조회합니다.
// 조회 성공 시 (알람 slice, true) 반환, 실패 또는 결과 없음 시 (nil, false) 반환
func GetAlarmsByParentCode(parentCode string) ([]Alarm, bool) {
	sSystemLog.Debugf("🔍 알람 조회 시작: ParentCode=%s", parentCode)

	// 알람 설정 파일 로드
	alarms, err := ReadAlarmConfig()
	if err != nil {
		sSystemLog.Errorf("❌ 알람 설정 파일 읽기 실패: %v", err)
		return nil, false
	}

	// ParentCode 기준 필터링
	var filteredAlarms []Alarm
	for _, alarm := range alarms {
		if alarm.ParentCode == parentCode {
			filteredAlarms = append(filteredAlarms, alarm)
		}
	}

	// 결과 반환
	if len(filteredAlarms) == 0 {
		sSystemLog.Warnf("⚠️ ParentCode=%s 에 해당하는 알람이 없습니다.", parentCode)
		return nil, false
	}

	sSystemLog.Infof("✅ 알람 조회 완료: ParentCode=%s, 결과 수=%d", parentCode, len(filteredAlarms))
	return filteredAlarms, true
}

// ReadLoggerMasterConfig 함수는 로거 마스터 설정 파일을 읽어 구조체 배열로 반환합니다.
// 실패 시 오류와 함께 nil 반환
func ReadLoggerMasterConfig() ([]LoggerMaster, error) {
	filePath := ConfigPaths["loggerMaster"]
	sSystemLog.Debugf("📥 로거 마스터 설정 파일 읽기 시도: %s", filePath)

	var loggerMaster []LoggerMaster

	// 파일 읽기
	bytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ 로거 마스터 설정 파일 읽기 실패: %v", err)
		return nil, err
	}

	// JSON → 구조체 파싱
	err = json.Unmarshal(bytes, &loggerMaster)
	if err != nil {
		sSystemLog.Errorf("❌ 로거 마스터 설정 언마샬링 실패: %v", err)
		return nil, err
	}

	sSystemLog.Infof("✅ 로거 마스터 설정 로드 완료: %d개 항목", len(loggerMaster))
	return loggerMaster, nil
}

// ReadLoggerListConfig 함수는 로거 리스트 설정 파일을 읽고 LoggerList 배열로 반환합니다.
// 설정 파일 로딩 또는 파싱에 실패하면 오류와 함께 nil 반환
func ReadLoggerListConfig() ([]LoggerList, error) {
	filePath := ConfigPaths["loggerList"]
	sSystemLog.Debugf("📥 로거 리스트 설정 파일 읽기 시도: %s", filePath)

	var loggerList []LoggerList

	// JSON 파일 읽기
	bytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		sSystemLog.Errorf("❌ 로거 리스트 설정 파일 읽기 실패: %v", err)
		return nil, err
	}

	// JSON 언마샬링 → 구조체
	err = json.Unmarshal(bytes, &loggerList)
	if err != nil {
		sSystemLog.Errorf("❌ 로거 리스트 설정 언마샬링 실패: %v", err)
		return nil, err
	}

	sSystemLog.Debugf("✅ 로거 리스트 설정 로드 완료: %d개 항목", len(loggerList))
	return loggerList, nil
}

// ReadLoggerListByParentCode 함수는 주어진 ParentCode에 해당하는 로거 리스트만 필터링하여 반환합니다.
// 전체 설정을 읽고, ParentCode 기준으로 필요한 항목만 추출합니다.
func ReadLoggerListByParentCode(parentCode string) ([]LoggerList, error) {
	sSystemLog.Debugf("🔍 LoggerList 필터링 시작: ParentCode=%s", parentCode)

	// 전체 로거 리스트 설정 읽기
	loggerList, err := ReadLoggerListConfig()
	if err != nil {
		sSystemLog.Errorf("❌ LoggerList 설정 로드 실패: %v", err)
		return nil, err
	}

	// 필터링
	var filteredList []LoggerList
	for _, logger := range loggerList {
		if logger.ParentCode == parentCode {
			filteredList = append(filteredList, logger)
		}
	}

	sSystemLog.Debugf("✅ 필터링된 LoggerList 항목 수: %d (ParentCode=%s)", len(filteredList), parentCode)
	return filteredList, nil
}

// GetMacAddress 함수는 시스템에서 활성화된 네트워크 인터페이스 중 첫 번째로 확인 가능한 MAC 주소를 문자열 형태로 반환합니다.
func GetMacAddress() (string, error) {
	sSystemLog.Debugf("🧭 MAC 주소 조회 시작")

	interfaces, err := net.Interfaces()
	if err != nil {
		sSystemLog.Errorf("❌ 네트워크 인터페이스 조회 실패: %v", err)
		return "FF:FF:FF:FF:FF:FF", err // 실패 시 기본값 반환
	}

	for _, interf := range interfaces {
		if interf.Flags&net.FlagUp != 0 && len(interf.HardwareAddr) != 0 {
			mac := interf.HardwareAddr.String()
			sSystemLog.Infof("✅ MAC 주소 탐지: %s (인터페이스: %s)", mac, interf.Name)
			return mac, nil
		}
	}

	sSystemLog.Warnf("⚠️ MAC 주소를 가진 활성 인터페이스를 찾지 못함")
	return "FF:FF:FF:FF:FF:FF", fmt.Errorf("활성화된 네트워크 인터페이스 없음")
}

// toJSON 인터페이스를 JSON 바이트 슬라이스로 변환
func toJSON(v interface{}) []byte {
	bytes, err := json.Marshal(v)
	if err != nil {
		// log.Errorf("[pkg/common/sConfig/config.go] [toJSON()] JSON 마샬링 오류: %v", err)
		return nil
	}
	return bytes
}

func ReadFile(filePath string) ([]byte, error) {
	return ioutil.ReadFile(filePath)
}

func WriteFile(filePath string, data []byte) error {
	return ioutil.WriteFile(filePath, data, 0644)
}
