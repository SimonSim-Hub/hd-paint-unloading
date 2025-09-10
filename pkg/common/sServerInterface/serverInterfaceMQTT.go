// sServerInterface ******************************************************************************************
// 패키지명 : sServerInterface
// 기능     : MQTT 설정 초기화, 수신 설정 처리 및 주기적 설정 전송
// 비고     : 설정 요청(GET)/설정 저장(SET)/주기적 siteConfig 송신 포함
// ************************************************************************************************

package sServerInterface

import (
	"encoding/json"
	"fmt"
	"iotedge-airblowing/pkg/common/sConfig"
	"iotedge-airblowing/pkg/common/sSystemLog"
	"iotedge-airblowing/pkg/communication/sMqtt"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// InitMQTT *********************************************************************************************
// ********** 기능    : MQTT 클라이언트 초기화, 설정 구독 및 주기 전송
// ********** 비고    : 설정된 MAC 주소 기준으로 GET/SET 토픽 구독 및 전송 루틴 실행
// *****************************************************************************************************
func InitMQTT() {
	sSystemLog.Infof("MQTT 서버 설정 시작")

	configMutex.RLock()
	siteConfig, err := sConfig.ReadSiteConfig()
	if err != nil {
		sSystemLog.Errorf("설정 파일 읽기 실패: %v", err)
		configMutex.RUnlock()
		return
	}
	configMutex.RUnlock()

	if !siteConfig.MqttUseYN {
		sSystemLog.Infof("서버 인터페이스 MQTT 비활성화")
		return
	}

	client, err := sMqtt.ConnectMQTT(siteConfig.MqttUrl, siteConfig.Name, false, "", "")
	if err != nil {
		sSystemLog.Errorf("MQTT 연결 실패: %v", err)
		return
	}

	macAddress, err := sConfig.GetMacAddress()
	if err != nil {
		sSystemLog.Errorf("MAC 주소 가져오기 실패: %v", err)
		return
	}

	// MQTT 토픽 정의
	getTopic := fmt.Sprintf("api/config/get/%s/#", macAddress)
	setTopic := fmt.Sprintf("api/config/set/%s/#", macAddress)

	// 설정 요청(GET) 구독 처리
	if token := client.Subscribe(getTopic, 0, func(client mqtt.Client, msg mqtt.Message) {
		handleGetConfig(client, msg, siteConfig)
	}); token.Wait() && token.Error() != nil {
		sSystemLog.Errorf("getTopic 구독 실패: %v", token.Error())
	}

	// 설정 저장(SET) 구독 처리
	if token := client.Subscribe(setTopic, 0, func(client mqtt.Client, msg mqtt.Message) {
		handleSetConfig(client, msg)
	}); token.Wait() && token.Error() != nil {
		sSystemLog.Errorf("setTopic 구독 실패: %v", token.Error())
	}

	go sendSiteConfigViaMqtt(client, siteConfig)
	sSystemLog.Infof("MQTT 서버 설정 완료")
}

// handleGetConfig ********************************************************************************************
// ********** 기능    : 설정 요청(GET) 수신 시 파일을 읽고 해당 토픽으로 전송
// ********** INPUT   : MQTT 메시지 (요청된 설정 종류 payload 포함)
// ***********************************************************************************************************
func handleGetConfig(client mqtt.Client, msg mqtt.Message, siteConfig *sConfig.SiteConfig) {
	configType := string(msg.Payload())
	configPath, ok := sConfig.ConfigPaths[configType]
	if !ok {
		sSystemLog.Fmt("잘못된 설정 유형 요청됨: %s", configType)
		return
	}

	data, err := sConfig.ReadFile(configPath)
	if err != nil {
		sSystemLog.Fmt("설정 파일을 읽지 못했습니다: %v", err)
		return
	}

	macAddress, err := sConfig.GetMacAddress()
	if err != nil {
		sSystemLog.Fmt("MAC 주소를 가져오는데 실패하였습니다: %v", err)
		return
	}

	topic := fmt.Sprintf("api/config/data/%s/%s", macAddress, configType)
	sSystemLog.Fmt("설정 데이터를 MQTT로 보냅니다: 토픽 - %s", topic)

	if err := sMqtt.PublishMessage(client, topic, 0, string(data)); err != nil {
		sSystemLog.Fmt("MQTT로 메시지 전송 실패: %s", err)
	} else {
		sSystemLog.Fmt("MQTT로 메시지 전송 성공: 토픽 - %s, 데이터 - %s", topic, string(data))
	}
}

// handleSetConfig *********************************************************************************************
// ********** 기능    : 설정 저장(SET) 요청 수신 시 파일 저장 및 응답 전송
// ********** INPUT   : MQTT 메시지 (topic에 설정 종류, payload는 JSON 데이터)
// ***********************************************************************************************************
func handleSetConfig(client mqtt.Client, msg mqtt.Message) {
	topicParts := strings.Split(msg.Topic(), "/")
	if len(topicParts) != 5 {
		sSystemLog.Fmt("잘못된 설정 주소: %s", msg.Topic())
		return
	}
	macAddress := topicParts[3]
	configType := topicParts[4]

	sSystemLog.Fmt("처리중인 설정 유형: %s, MAC 주소: %s", configType, macAddress)

	configPath, ok := sConfig.ConfigPaths[configType]
	if !ok {
		sSystemLog.Fmt("잘못된 설정 유형 요청됨: %s", configType)
		return
	}

	// JSON 유효성 검사
	var configData json.RawMessage
	if err := json.Unmarshal(msg.Payload(), &configData); err != nil {
		sSystemLog.Fmt("JSON 데이터 파싱 실패: %v", err)
		return
	}

	if err := sConfig.WriteFile(configPath, configData); err != nil {
		sSystemLog.Fmt("설정 파일 쓰기 실패: %v", err)
		return
	}

	sSystemLog.Fmt("설정이 성공적으로 업데이트되었습니다: %s, MAC 주소: %s", configType, macAddress)
	sMqtt.PublishMessage(client, fmt.Sprintf("api/config/updated/%s/%s", macAddress, configType), 0, "Updated successfully")
}

// sendSiteConfigViaMqtt ***************************************************************************************
// ********** 기능    : 주기적으로 site 설정 정보를 MQTT로 전송
// ********** 비고    : 설정 간격은 siteConfig.MqttInterval 기준 (ms 단위)
// ***********************************************************************************************************
func sendSiteConfigViaMqtt(client mqtt.Client, siteConfig *sConfig.SiteConfig) {
	topicName := "site/configuration"
	ticker := time.NewTicker(time.Duration(siteConfig.MqttInterval) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if !client.IsConnected() {
				sSystemLog.Errorf("MQTT 클라이언트 연결 끊김, 재연결 시도")
				sMqtt.CheckAndReconnectMQTTClient(client)
				continue
			}

			siteJson, err := json.Marshal(siteConfig)
			if err != nil {
				sSystemLog.Errorf("Site Interface 데이터 JSON 변환 실패: %s", err.Error())
				continue
			}

			messageBody := string(siteJson)
			if err := sMqtt.PublishMessage(client, topicName, 0, messageBody); err != nil {
				sSystemLog.Errorf("MQTT로 메시지 전송 실패: %s", err)
			} else {
				sSystemLog.Debugf("MQTT로 메시지 전송 성공: %s", messageBody)
			}
		}
	}
}
