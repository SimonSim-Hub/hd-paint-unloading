package sMqtt

import (
	"errors"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"iotedge-airblowing/pkg/common/sSystemLog"
	"sync"
	"time"
)

var (
	reconnectLock      sync.Mutex
	reconnectingStatus bool
)

// ConnectMQTT 함수는 지정된 브로커 URL과 클라이언트 ID를 사용하여 MQTT 브로커에 연결을 시도합니다.
func ConnectMQTT(brokerURL string, clientID string, useAuth bool, username string, password string) (mqtt.Client, error) {
	opts := mqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(clientID).
		SetCleanSession(true).
		SetConnectTimeout(8 * time.Second) // 8초의 연결 타임아웃 설정

	if useAuth {
		opts.SetUsername(username)
		opts.SetPassword(password)
	}

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		errMsg := fmt.Sprintf("MQTT 브로커에 대한 초기 연결 실패: %v", token.Error())
		sSystemLog.Errorf(errMsg)

		// 재연결 로직 추가
		for {
			sSystemLog.Debugf("재연결 시도...")
			token := client.Connect()
			if token.Wait() && token.Error() == nil {
				sSystemLog.Infof("MQTT 브로커 '%s'에 성공적으로 재연결되었습니다.", brokerURL)
				return client, nil
			} else {
				sSystemLog.Errorf("재연결 실패: %v", token.Error())
			}
			time.Sleep(10 * time.Second) // 재연결 시도 간의 대기 시간
		}
	}

	sSystemLog.Infof("MQTT 브로커 '%s'에 성공적으로 연결되었습니다.", brokerURL)
	return client, nil
}

// CheckAndReconnectMQTTClient 함수는 MQTT 클라이언트가 연결이 끊어진 경우 재연결을 시도합니다.
func CheckAndReconnectMQTTClient(client mqtt.Client) {
	reconnectLock.Lock()
	if reconnectingStatus {
		sSystemLog.Warnf("이미 재연결 시도 중입니다.")
		reconnectLock.Unlock()
		return
	}
	reconnectingStatus = true
	reconnectLock.Unlock()

	defer func() {
		reconnectLock.Lock()
		reconnectingStatus = false
		reconnectLock.Unlock()
	}()

	// 연결이 다시 확립될 때까지 재연결 시도
	for {
		if client.IsConnectionOpen() {
			sSystemLog.Infof("클라이언트가 이미 연결되어 있습니다.")
			break
		}
		sSystemLog.Debugf("재연결 시도...")
		client.Connect()

		if client.IsConnectionOpen() {
			sSystemLog.Infof("MQTT 클라이언트 재연결 성공.")
			break
		} else {
			sSystemLog.Errorf("재연결 실패.")
		}
		time.Sleep(10 * time.Second)
	}
}

// PublishMessage 제공된 MQTT 클라이언트를 사용하여 지정된 토픽에 메시지를 발행합니다.
// 클라이언트가 브로커에 연결되어 있지 않거나 메시지 전송에 실패할 경우 오류를 반환합니다.
// QoS는 메시지 전송의 품질을 보장하기 위한 설정으로, 0(최대 한 번), 1(적어도 한 번), 2(정확히 한 번) 중 선택할 수 있습니다.
func PublishMessage(client mqtt.Client, topic string, qos byte, message string) error {
	sSystemLog.Debugf("메시지 발행 시도: '%s' -> '%s' [QoS: %d]", message, topic, qos)

	// 클라이언트의 연결 상태를 확인합니다.
	if !client.IsConnectionOpen() {
		sSystemLog.Warnf("클라이언트가 MQTT 브로커에 연결되어 있지 않습니다.")
		return errors.New("MQTT 클라이언트가 브로커에 연결되어 있지 않습니다.")
	}

	// 설정된 QoS로 메시지를 발행합니다. Retained 메시지는 아닙니다.
	token := client.Publish(topic, qos, false, message)
	token.Wait() // 메시지 전송이 완료될 때까지 대기합니다.

	// 전송에 실패한 경우, 오류 로그를 출력하고 오류를 반환합니다.
	if token.Error() != nil {
		sSystemLog.Errorf("메시지 전송 실패, 토픽: '%s', 오류: %v", topic, token.Error())
		return token.Error()
	}

	// 메시지 전송이 성공적으로 완료되었을 경우, 성공 로그를 출력합니다.
	sSystemLog.Debugf("메시지를 토픽 '%s' [QoS: %d]에 성공적으로 전송했습니다.", topic, qos)
	return nil
}
