package sModbus

import (
	"encoding/binary"
	"fmt"
	"github.com/goburrow/modbus"
	"iotedge-unloading/pkg/common/sConfig"
	"iotedge-unloading/pkg/common/sSystemLog"
	"iotedge-unloading/pkg/communication/sCommon"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var modbusClients sync.Map // map[string]modbus.Client, 키는 network.Code

type DataBlock struct {
	Start uint16
	End   uint16
}

type Client interface {
	ReadInputRegisters(address uint16, quantity uint16) ([]byte, error)
	ReadHoldingRegisters(address uint16, quantity uint16) ([]byte, error)
}

// InitModbusClient 함수는 주어진 Modbus TCP 네트워크 설정을 바탕으로
// Modbus TCP 클라이언트를 초기화하고 연결을 수립하며, 전역 맵(modbusClients)에 저장합니다.
func InitModbusClient(network *sConfig.ModbusTCPNetwork) (modbus.Client, error) {
	sSystemLog.Infof("🌐 [%s] Modbus TCP 클라이언트 초기화 시작 (IP: %s, Port: %d, SlaveID: %d, Timeout: %dms)",
		network.Code, network.IP, network.Port, network.SlaveID, network.Timeout)

	// TCP 핸들러 생성
	handler := modbus.NewTCPClientHandler(fmt.Sprintf("%s:%d", network.IP, network.Port))
	handler.Timeout = time.Duration(network.Timeout) * time.Millisecond
	handler.SlaveId = byte(network.SlaveID)

	// Modbus TCP 연결 시도
	sSystemLog.Debugf("🔌 [%s] Modbus TCP 핸들러 연결 시도...", network.Code)
	err := handler.Connect()
	if err != nil {
		sSystemLog.Errorf("❌ [%s] Modbus TCP 연결 실패 (IP: %s, Port: %d): %v",
			network.Code, network.IP, network.Port, err)
		return nil, err
	}

	sSystemLog.Infof("✅ [%s] Modbus TCP 연결 성공 (IP: %s, Port: %d)",
		network.Code, network.IP, network.Port)
	sSystemLog.Fmt("Modbus TCP 연결 성공: IP %s, Port %d", network.IP, network.Port)

	// Modbus 클라이언트 생성
	client := modbus.NewClient(handler)

	// 전역 맵에 클라이언트 저장
	modbusClients.Store(network.Code, client)
	sSystemLog.Debugf("🗂️ [%s] 클라이언트가 전역 modbusClients 맵에 저장됨", network.Code)

	return client, nil
}

// getClientByCode 함수는 주어진 네트워크 코드(code)에 해당하는 Modbus 클라이언트를
// 전역 맵(modbusClients)에서 조회하여 반환합니다.
// 클라이언트를 찾지 못하거나 타입이 일치하지 않으면 nil을 반환합니다.
func getClientByCode(code string) modbus.Client {
	sSystemLog.Debugf("🔍 [%s] Modbus 클라이언트 조회 시도", code)

	rawClient, ok := modbusClients.Load(code)
	if !ok {
		sSystemLog.Warnf("⚠️ [%s] 전역 클라이언트 맵에 존재하지 않음", code)
		return nil
	}

	client, ok := rawClient.(modbus.Client)
	if !ok {
		sSystemLog.Errorf("❌ [%s] 클라이언트 타입 변환 실패: %T", code, rawClient)
		return nil
	}

	sSystemLog.Debugf("✅ [%s] Modbus 클라이언트 조회 성공", code)
	return client
}

// ReadAndProcessModbusData 함수는 주어진 Modbus 태그 배열을 네트워크 코드에 따라 그룹화된 블록 단위로 읽고,
// 읽은 데이터를 파싱하여 태그 맵에 반영합니다. 병렬로 각 블록을 처리하며, 오류 발생 시 재연결을 시도합니다.
func ReadAndProcessModbusData(tags []sConfig.Tag, networkCode string) error {
	dataBlocks := calculateDataBlocks(tags, networkCode)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	sSystemLog.Debugf("🚀 [%s] Modbus 태그 %d개, 블록 %d개 처리 시작", networkCode, len(tags), len(dataBlocks))

	for _, block := range dataBlocks {
		wg.Add(1)
		go func(b DataBlock) {
			defer wg.Done()

			start := b.Start
			quantity := uint16(b.End - b.Start + 1)

			var results []byte
			var err error
			startTime := time.Now()

			for {
				// 항상 최신 클라이언트 조회
				client := getClientByCode(networkCode)
				if client == nil {
					sSystemLog.Errorf("❌ [%s] 클라이언트 조회 실패, 스레드 종료", networkCode)
					return
				}

				// 주소 범위에 따라 함수 선택
				if start >= 30000 && start < 40000 {
					results, err = client.ReadInputRegisters(start-30000, quantity)
				} else if start >= 40000 && start < 50000 {
					results, err = client.ReadHoldingRegisters(start-40000, quantity)
				} else {
					sSystemLog.Warnf("⚠️ [%s] 잘못된 주소 범위: %v", networkCode, start)
					return
				}

				if err == nil {
					break // 성공
				}

				sSystemLog.Warnf("🛑 [%s] 블록 읽기 실패 (주소 %d-%d): %v", networkCode, start, start+quantity-1, err)

				// 재연결 시도
				if rawNet, ok := sConfig.GetNetworkByCode(networkCode); ok {
					if network, ok := rawNet.(*sConfig.ModbusTCPNetwork); ok {
						newClient, connErr := InitModbusClient(network)
						if connErr == nil {
							modbusClients.Store(networkCode, newClient)
							sSystemLog.Infof("🔁 [%s] Modbus 클라이언트 재연결 성공", networkCode)
							continue // 재시도
						} else {
							sSystemLog.Errorf("❌ [%s] Modbus 재연결 실패: %v", networkCode, connErr)
						}
					} else {
						sSystemLog.Warnf("⚠️ [%s] 타입이 ModbusTCPNetwork가 아님", networkCode)
					}
				} else {
					sSystemLog.Warnf("⚠️ [%s] 네트워크 설정 조회 실패", networkCode)
				}

				// 실패 후 재시도 대기
				time.Sleep(300 * time.Millisecond)
			}

			elapsed := time.Since(startTime).Milliseconds()
			if err != nil {
				sSystemLog.Errorf("❌ [%s] 데이터 읽기 최종 실패 (주소 %d-%d, %dms): %v", networkCode, start, start+quantity-1, elapsed, err)
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}

			sSystemLog.Debugf("✅ [%s] 블록 처리 성공 (주소 %d-%d, %dms)", networkCode, start, start+quantity-1, elapsed)

			// byte → uint16 배열로 변환
			var results16 []uint16
			for i := 0; i < len(results); i += 2 {
				if i+1 < len(results) {
					results16 = append(results16, binary.BigEndian.Uint16(results[i:i+2]))
				}
			}

			// 태그 데이터 맵에 저장
			mapTagData(results16, tags, start)
		}(block)
	}

	wg.Wait()

	if firstErr != nil {
		sSystemLog.Errorf("❌ [%s] 전체 블록 처리 중 최초 오류 발생: %v", networkCode, firstErr)
	} else {
		sSystemLog.Debugf("✅ [%s] 모든 Modbus 블록 처리 완료", networkCode)
	}

	return firstErr
}

// mapTagData 함수는 읽어온 레지스터 값을 바탕으로 각 태그에 해당하는 데이터를 파싱하고,
// 변환된 값을 sCommon.CurrentTagDataMap 에 저장합니다.
func mapTagData(results16 []uint16, tags []sConfig.Tag, startAddress uint16) {
	for _, tag := range tags {
		// 1. 태그 주소 파싱
		tagAddressInt, err := strconv.Atoi(tag.Address)
		if err != nil {
			sSystemLog.Errorf("❌ 태그 주소 파싱 실패: 이름=%s, 주소=%s, 오류=%v", tag.Name, tag.Address, err)
			continue
		}

		// 2. 해당 블록 내 포함 여부 확인
		if tagAddressInt < int(startAddress) || tagAddressInt >= int(startAddress)+len(results16) {
			// 반복 로그 방지용으로 Debug 레벨로 낮춰 출력하거나 한번만 출력하도록 개선 가능
			sSystemLog.Debugf("⏭️ 태그 제외: 이름=%s, 주소=%d, 블록시작=%d", tag.Name, tagAddressInt, startAddress)
			continue
		}

		// 3. 바이트 수 계산 및 레지스터 추출
		byteCount := sCommon.GetByteCountForType(tag.Type, int(tag.Length))
		dataBytes := make([]byte, byteCount)
		offset := tagAddressInt - int(startAddress)

		for i := 0; i < byteCount/2; i++ {
			if offset+i < len(results16) {
				binary.BigEndian.PutUint16(dataBytes[i*2:], results16[offset+i])
			}
		}

		// 4. 바이트 스왑 처리
		if tag.ByteSwap {
			swapped, err := sCommon.SwapBytes(dataBytes)
			if err != nil {
				sSystemLog.Errorf("❌ 바이트 스왑 실패: 태그=%s, 오류=%v", tag.Code, err)
				continue
			}
			dataBytes = swapped
		}

		// 5. 바이트 → 타입 변환
		value, err := sCommon.ConvertBytesToTagType(dataBytes, tag.Type)
		if err != nil {
			sSystemLog.Errorf("❌ 데이터 변환 실패: 태그=%s, 주소=%s, 오류=%v", tag.Code, tag.Address, err)
			continue
		}

		// 6. 스케일링 처리
		scaledValue := value
		if tag.Scaling {
			scaledValue = sCommon.ApplyScaling(value, tag.Scale, tag.Offset)
		}

		// 7. 전역 맵에 태그 값 저장
		sCommon.CurrentTagDataMap.Store(tag.Code, sCommon.TagData{
			TagInfo: tag,
			Value:   scaledValue,
		})

		// 8. 디버그 출력
		sSystemLog.Debugf("📥 태그 처리 완료: 이름=%s, 코드=%s, 주소=%d, 타입=%s, 원값=%v, 스케일=%v", tag.Name, tag.Code, tagAddressInt, tag.Type, value, scaledValue)
	}
}

// calculateDataBlocks 함수는 주어진 태그 목록 중 해당 네트워크 코드에 해당하는 태그들을
// 주소 기준으로 정렬하고, 125 레지스터 단위로 분할하여 블록 목록을 생성합니다.
func calculateDataBlocks(tags []sConfig.Tag, networkCode string) []DataBlock {
	var blocks []DataBlock

	// 1. 태그 목록 유효성 확인
	if len(tags) == 0 {
		sSystemLog.Warnf("🚫 태그 배열이 비어 있습니다.")
		return blocks
	}

	// 2. 네트워크 코드 필터링
	filteredTags := []sConfig.Tag{}
	for _, tag := range tags {
		if tag.ParentCode == networkCode {
			filteredTags = append(filteredTags, tag)
		}
	}

	if len(filteredTags) == 0 {
		sSystemLog.Warnf("⚠️ 네트워크 코드 '%s'에 해당하는 태그가 없습니다.", networkCode)
		return blocks
	}

	sSystemLog.Debugf("📋 '%s' 네트워크 태그 수: %d개", networkCode, len(filteredTags))

	// 3. 주소 순으로 정렬
	sort.Slice(filteredTags, func(i, j int) bool {
		addr1, _ := strconv.Atoi(filteredTags[i].Address)
		addr2, _ := strconv.Atoi(filteredTags[j].Address)
		return addr1 < addr2
	})

	// 4. 주소 기반 블록 생성
	const maxRegisterCount = 125
	start := -1
	end := -1

	for _, tag := range filteredTags {
		address, _ := strconv.Atoi(tag.Address)
		tagEnd := calculateTagEndAddress(address, tag)

		if start == -1 {
			// 첫 블록 시작점 설정
			start = address
			end = tagEnd
			continue
		}

		// 현재 블록에 태그가 들어갈 수 없으면 블록 종료
		if tagEnd-start+1 > maxRegisterCount {
			blocks = append(blocks, DataBlock{Start: uint16(start), End: uint16(end)})
			sSystemLog.Debugf("🔹 블록 생성: [%d - %d]", start, end)
			start = address
			end = tagEnd
		} else {
			// 블록 확장
			if tagEnd > end {
				end = tagEnd
			}
		}
	}

	// 5. 마지막 블록 처리
	if start != -1 && end >= start {
		blocks = append(blocks, DataBlock{Start: uint16(start), End: uint16(end)})
		sSystemLog.Debugf("🔸 마지막 블록 추가: [%d - %d]", start, end)
	}

	sSystemLog.Debugf("✅ 생성된 데이터 블록 수: %d개 (네트워크=%s)", len(blocks), networkCode)
	return blocks
}

// WriteModbusTagValue 함수는 주어진 태그 코드에 해당하는 Modbus 장치에 데이터를 기록합니다.
func WriteModbusTagValue(tagCode string, value string) error {
	// 1. 현재 태그 정보 조회
	raw, ok := sCommon.CurrentTagDataMap.Load(tagCode)
	if !ok {
		return fmt.Errorf("태그 코드 %s 를 찾을 수 없습니다", tagCode)
	}
	tag := raw.(sCommon.TagData).TagInfo
	sSystemLog.Debugf("📝 Modbus 태그 쓰기 요청 - 태그: %s, 값: %s", tag.Code, value)

	// 2. 최신 클라이언트 조회
	client := getClientByCode(tag.ParentCode)
	if client == nil {
		return fmt.Errorf("Modbus 클라이언트를 찾을 수 없습니다: 네트워크=%s", tag.ParentCode)
	}

	// 3. 주소 파싱
	address, err := strconv.Atoi(tag.Address)
	if err != nil {
		return fmt.Errorf("태그 주소 파싱 실패: %v", err)
	}

	// 4. 데이터 변환 (타입에 따라)
	var data []byte
	switch strings.ToLower(tag.Type) {
	case "ascii":
		byteLength := tag.Length
		data = make([]byte, byteLength)
		copy(data, []byte(value))
		if tag.ByteSwap {
			for i := 0; i+1 < len(data); i += 2 {
				data[i], data[i+1] = data[i+1], data[i]
			}
		}
	case "unicode":
		runes := []rune(value)
		byteLength := tag.Length
		data = make([]byte, byteLength)
		for i := 0; i < len(runes) && i*2+1 < int(byteLength); i++ {
			codepoint := uint16(runes[i])
			binary.BigEndian.PutUint16(data[i*2:], codepoint)
			if tag.Code == "T000012" || tag.Code == "T000017" {
				sSystemLog.Debugf("[DEBUG][%s] '%c' → 코드포인트: %d (0x%X)", tag.Code, runes[i], codepoint, codepoint)
			}
		}
		if tag.ByteSwap {
			for i := 0; i+1 < len(data); i += 2 {
				data[i], data[i+1] = data[i+1], data[i]
			}
		}
	case "int16":
		v, _ := strconv.ParseInt(value, 10, 16)
		data = make([]byte, 2)
		binary.BigEndian.PutUint16(data, uint16(int16(v)))
	case "uint16":
		v, _ := strconv.ParseUint(value, 10, 16)
		data = make([]byte, 2)
		binary.BigEndian.PutUint16(data, uint16(v))
	case "int32":
		v, _ := strconv.ParseInt(value, 10, 32)
		data = make([]byte, 4)
		binary.BigEndian.PutUint32(data, uint32(v))
	case "uint32":
		v, _ := strconv.ParseUint(value, 10, 32)
		data = make([]byte, 4)
		binary.BigEndian.PutUint32(data, uint32(v))
	case "float":
		f, _ := strconv.ParseFloat(value, 32)
		bits := math.Float32bits(float32(f))
		data = make([]byte, 4)
		binary.BigEndian.PutUint32(data, bits)
	case "double":
		f, _ := strconv.ParseFloat(value, 64)
		bits := math.Float64bits(f)
		data = make([]byte, 8)
		binary.BigEndian.PutUint64(data, bits)
	default:
		return fmt.Errorf("지원되지 않는 태그 타입: %s", tag.Type)
	}

	// 5. 바이트 스왑 (필요 시)
	if tag.ByteSwap && tag.Type != "unicode" && tag.Type != "ascii" && len(data)%2 == 0 {
		for i := 0; i+1 < len(data); i += 2 {
			data[i], data[i+1] = data[i+1], data[i]
		}
	}

	// 6. 쓰기 명령 수행
	registerCount := len(data) / 2
	offset := uint16(address - 40000)

	_, err = client.WriteMultipleRegisters(offset, uint16(registerCount), data)
	if err != nil {
		sSystemLog.Errorf("❌ Modbus Write 실패: 태그=%s, 주소=%d, 값=%s, 오류=%v", tag.Code, address, value, err)
		return err
	}

	sSystemLog.Infof("✅ Modbus Write 성공: 태그=%s, 주소=%d, 값=%s", tag.Code, address, value)
	return nil
}

// calculateTagEndAddress 함수는 주어진 태그의 시작 주소와 타입/길이를 기반으로 끝 주소를 계산합니다.
// 내부적으로는 레지스터 개수를 계산해 이를 주소에 더한 값을 반환합니다.
func calculateTagEndAddress(startAddress int, tag sConfig.Tag) int {
	// 태그의 타입 및 길이에 따라 읽어야 할 레지스터 수 계산
	readLength := sCommon.GetRegisterLength(tag)

	// 유효하지 않은 경우 최소 1레지스터로 보정
	if readLength < 1 {
		sSystemLog.Warnf("⚠️ 태그 레지스터 길이 계산이 1 미만입니다. 보정 적용 (태그=%s, 계산값=%d)", tag.Code, readLength)
		readLength = 1
	}

	endAddress := startAddress + readLength - 1

	sSystemLog.Debugf("📐 태그 주소 계산: 태그=%s, 시작주소=%d, 길이=%d → 끝주소=%d", tag.Code, startAddress, readLength, endAddress)

	return endAddress
}
