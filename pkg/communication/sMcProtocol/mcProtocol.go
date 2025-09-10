package sMcProtocol

import (
	"encoding/binary"
	"fmt"
	"github.com/future-architect/go-mcprotocol/mcp"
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

// MCProtocolClient 구조체는 MC Protocol TCP 클라이언트를 정의합니다.
type MCProtocolClient struct {
	client mcp.Client
}

// 전역 클라이언트 맵
var mcClients sync.Map // map[string]*MCProtocolClient

var mcProtoRWLock sync.Mutex

// MCWriteRequest Write 요청 구조체
type MCWriteRequest struct {
	TagCode string
	Value   string
}

// mcWriteChan Write 요청 채널 (패키지 전역)
var mcWriteChan = make(chan MCWriteRequest, 100)

// InitMCProtocolClient 함수는 주어진 네트워크 설정을 사용하여 MC Protocol TCP 클라이언트를 초기화하고 연결합니다.
func InitMCProtocolClient(network *sConfig.MCProtocolNetwork) (*MCProtocolClient, error) {
	client, err := mcp.New3EClient(network.IP, network.Port, mcp.NewLocalStation())
	if err != nil {
		sSystemLog.Fmt("MC Protocol TCP 클라이언트 초기화 실패: %v", err)
		sSystemLog.Errorf("MC Protocol TCP 클라이언트 초기화 실패: %v", err)
		return nil, err
	}

	// Health Check 무한 재시도
	for {
		if err := client.HealthCheck(); err != nil {
			sSystemLog.Fmt("MC Protocol 클라이언트 연결 확인 실패: %v", err)
			sSystemLog.Errorf("MC Protocol 클라이언트 연결 확인 실패: %v", err)
			time.Sleep(1 * time.Second)
		} else {
			break
		}
	}

	sSystemLog.Infof("MC Protocol TCP 클라이언트 초기화 성공: IP %s, Port %d", network.IP, network.Port)
	sSystemLog.Fmt("MC Protocol TCP 클라이언트 초기화 성공: IP %s, Port %d", network.IP, network.Port)

	mcClient := &MCProtocolClient{client: client}

	// ✅ 여기서 전역 맵에 등록
	RegisterMCProtocolClient(network.Code, mcClient)

	return mcClient, nil
}

// Read 함수는 지정된 주소에서 지정된 길이만큼 데이터를 읽습니다.
func (c *MCProtocolClient) Read(address string, length uint16) ([]byte, error) {
	mcProtoRWLock.Lock()
	defer mcProtoRWLock.Unlock()

	var data []byte
	var err error

	deviceName := string(address[0])
	offset, err := strconv.ParseInt(address[1:], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("주소 오프셋 파싱 실패: %v", err)
	}

	switch deviceName {
	case "D":
		data, err = c.client.Read("D", offset, int64(length))
	case "B":
		data, err = c.client.BitRead("B", offset, int64(length))
	default:
		err = fmt.Errorf("지원되지 않는 주소 형식: %s", address)
	}

	if err != nil {
		sSystemLog.Errorf("MC Protocol 데이터 읽기 실패: 주소=%s, 길이=%d, 오류: %v", address, length, err)
		return nil, err
	}

	registerBinary, err := mcp.NewParser().Do(data)
	if err != nil {
		sSystemLog.Errorf("데이터 파싱 실패: %v", err)
		return nil, err
	}

	return registerBinary.Payload, nil
}

// ReadAndProcessMCProtocolBlocks 함수는 D 번지와 B 번지 데이터를 병렬로 읽고 처리합니다.
func ReadAndProcessMCProtocolBlocks(client *MCProtocolClient, tags []sConfig.Tag, networkCode string) error {
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var finalErr error

	// D 영역 블록 분할 및 병렬 처리
	dTags := filterTagsByDevice(tags, networkCode, "D")
	dBlocks := calculateDataBlocks(dTags, "D")
	for _, block := range dBlocks {
		wg.Add(1)
		go func(b DataBlock) {
			defer wg.Done()
			if err := processBlock(client, b); err != nil {
				sSystemLog.Errorf("D 블록 처리 실패: 시작주소=%d, 길이=%d, 오류=%v", b.StartAddress, b.Length, err)
				errMu.Lock()
				finalErr = err
				errMu.Unlock()
			}
		}(block)
	}

	// B 영역 블록 분할 및 병렬 처리
	bTags := filterTagsByDevice(tags, networkCode, "B")
	bBlocks := calculateDataBlocks(bTags, "B")
	for _, block := range bBlocks {
		wg.Add(1)
		go func(b DataBlock) {
			defer wg.Done()
			if err := processBlock(client, b); err != nil {
				sSystemLog.Errorf("B 블록 처리 실패: 시작주소=%d, 길이=%d, 오류=%v", b.StartAddress, b.Length, err)
				errMu.Lock()
				finalErr = err
				errMu.Unlock()
			}
		}(block)
	}

	wg.Wait()
	return finalErr
}

// filterTagsByDevice 함수는 주어진 네트워크 코드와 장치 이름(D 또는 B)에 해당하는 태그를 필터링합니다.
func filterTagsByDevice(tags []sConfig.Tag, networkCode string, tagType string) []sConfig.Tag {
	var filteredTags []sConfig.Tag
	for _, tag := range tags {
		// networkCode가 동일하고, deviceName (첫 글자)이 태그 주소와 일치하는지 확인
		if tag.ParentCode == networkCode && string(tag.Address[0]) == tagType {
			filteredTags = append(filteredTags, tag)
		}
	}
	return filteredTags
}

// calculateSingleBlock 함수는 주어진 태그 목록을 연속된 하나의 데이터 블록으로 계산합니다.
func calculateDataBlocks(tags []sConfig.Tag, tagType string) []DataBlock {
	const maxWordsPerBlock = 960
	var blocks []DataBlock

	if len(tags) == 0 {
		return blocks
	}

	// 주소 오름차순 정렬
	sort.Slice(tags, func(i, j int) bool {
		addr1, _ := strconv.Atoi(tags[i].Address[1:])
		addr2, _ := strconv.Atoi(tags[j].Address[1:])
		return addr1 < addr2
	})

	i := 0
	for i < len(tags) {
		startAddr, _ := strconv.Atoi(tags[i].Address[1:])
		currentBlock := []sConfig.Tag{tags[i]}
		blockLength := sCommon.GetMCProtocolRegisterLength(tags[i])
		endAddr := startAddr + blockLength
		i++

		for i < len(tags) {
			addr, _ := strconv.Atoi(tags[i].Address[1:])
			length := sCommon.GetMCProtocolRegisterLength(tags[i])
			tagEnd := addr + length

			// 만약 추가할 태그가 256워드를 넘으면 끊는다
			if tagEnd-startAddr > maxWordsPerBlock {
				break
			}

			currentBlock = append(currentBlock, tags[i])
			if tagEnd > endAddr {
				endAddr = tagEnd
			}
			blockLength = endAddr - startAddr
			i++
		}

		blocks = append(blocks, DataBlock{
			TagType:      tagType,
			StartAddress: startAddr,
			Length:       uint16(blockLength),
			Tags:         currentBlock,
		})
	}

	return blocks
}

// processBlock 함수는 주어진 데이터 블록을 읽고 태그와 매핑합니다.
func processBlock(client *MCProtocolClient, block DataBlock) error {
	startAddr := block.StartAddress

	// 주소 차이에 따라 길이를 구함
	length := block.Length

	startTime := time.Now() // 시작 시간

	// 태그 유형에 따라 읽기 함수 분기
	var data []byte
	var err error
	if block.TagType == "D" {
		data, err = client.Read(fmt.Sprintf("D%d", startAddr), length)
	} else if block.TagType == "B" {
		data, err = client.Read(fmt.Sprintf("B%d", startAddr), length)
	} else {
		err = fmt.Errorf("지원되지 않는 태그 유형: %s", block.TagType)
	}

	elapsed := time.Since(startTime) // 경과 시간

	sSystemLog.Debugf("[MCProtocol] 블록 처리 완료: 태그타입=%s, 시작주소=%d, 종료주소=%d (길이=%d워드), 소요시간=%dms",
		block.TagType, startAddr, int(startAddr)+int(length), length, elapsed.Milliseconds())

	if err != nil {
		sSystemLog.Errorf("MC Protocol 데이터 블록 읽기 실패: 시작주소=%d, 길이=%d, 오류: %v", startAddr, length, err)
		return err
	}

	// 여기서 시작 주소, 종료 주소 출력
	sSystemLog.Debugf("[MCProtocol] 블록 처리 시작: 태그타입=%s, 시작주소=%d, 종료주소=%d (길이=%d워드)", block.TagType, startAddr, int(startAddr)+int(length), length)

	// 블록 데이터를 블록 내 태그에 매핑
	mapBlockDataToTags(data, block.Tags, startAddr)
	return nil
}

// mapBlockDataToTags 함수는 읽어온 데이터를 태그와 매핑합니다.
func mapBlockDataToTags(data []byte, tags []sConfig.Tag, startAddress int) {
	for _, tag := range tags {
		address, _ := strconv.Atoi(tag.Address[1:])

		// 1. 태그 타입에 따른 바이트 길이 계산 (워드 * 2)
		byteLength := sCommon.GetMCProtocolRegisterLength(tag) * 2

		// 2. 데이터에서 슬라이스할 시작/끝 위치 계산
		start := (address - startAddress) * 2
		end := start + byteLength

		// 3. 슬라이스 범위 체크
		if end > len(data) {
			sSystemLog.Errorf("슬라이스 범위 초과: 이름=%s, 주소=%s, 요청길이=%d, 실제데이터=%d", tag.Name, tag.Address, byteLength, len(data))
			continue
		}

		// 4. 슬라이스 추출
		tagData := make([]byte, byteLength)
		copy(tagData, data[start:end])

		// 5. byteSwap이 true인 경우 바이트 스왑 수행
		if tag.ByteSwap && len(tagData)%2 == 0 {
			wordLen := sCommon.GetMCProtocolRegisterLength(tag)

			// 5-1. 각 워드 내 바이트 스왑
			for i := 0; i < len(tagData); i += 2 {
				tagData[i], tagData[i+1] = tagData[i+1], tagData[i]
			}

			// 5-2. 워드 순서 전체 스왑 (2워드 이상일 때)
			if wordLen > 1 {
				for i, j := 0, len(tagData)-2; i < j; i, j = i+2, j-2 {
					tagData[i], tagData[j] = tagData[j], tagData[i]
					tagData[i+1], tagData[j+1] = tagData[j+1], tagData[i+1]
				}
			}
		}

		// 6. 타입에 맞게 변환
		value, err := sCommon.ConvertBytesToTagType(tagData, tag.Type)
		if err != nil {
			sSystemLog.Errorf("데이터 변환 실패: 이름=%s, 주소=%s, 오류=%v", tag.Name, tag.Address, err)
			continue
		}

		// 7. 스케일 적용 (필요한 경우)
		var scaledValue interface{} = value
		if tag.Scaling {
			scaledValue = sCommon.ApplyScaling(value, tag.Scale, tag.Offset)
		}

		// 8. 디버깅 로그 출력
		sSystemLog.Debugf("[MCProtocol] 태그 수신: 이름=%s, 주소=%s, 타입=%s, 값=%v", tag.Name, tag.Address, tag.Type, scaledValue)

		// 9. 최종 값 저장
		sCommon.CurrentTagDataMap.Store(tag.Code, sCommon.TagData{
			TagInfo: tag,
			Value:   scaledValue,
		})
	}
}

// DataBlock 구조체는 데이터 블록의 시작 주소, 길이, 그리고 해당하는 태그 목록을 정의합니다.
type DataBlock struct {
	TagType      string        // "D" 또는 "B" 등의 태그 유형
	StartAddress int           // 블록의 시작 주소
	Length       uint16        // 블록의 길이 (워드 단위)
	Tags         []sConfig.Tag // 블록에 포함된 태그 목록
}

// RegisterMCProtocolClient 함수는 네트워크 코드에 해당하는 클라이언트를 전역 맵에 저장합니다.
func RegisterMCProtocolClient(networkCode string, client *MCProtocolClient) {
	mcClients.Store(networkCode, client)
}

func StartMCWriteWorker() {
	go func() {
		for req := range mcWriteChan {
			// 실제 Write 실행 (기존 함수 그대로 사용)
			_ = WriteMCProtocolTagValue(req.TagCode, req.Value)
			// 여기서만 sleep!
			time.Sleep(100 * time.Millisecond)
		}
	}()
}

func EnqueueMCWrite(tagCode string, value string) {
	mcWriteChan <- MCWriteRequest{TagCode: tagCode, Value: value}
}

// WriteMCProtocolTagValue 함수는 태그 코드와 값만으로 해당 PLC에 Write 수행
func WriteMCProtocolTagValue(tagCode string, value string) error {
	// 0. 뮤텍스 락
	mcProtoRWLock.Lock()
	defer mcProtoRWLock.Unlock()

	// 1. 태그 정보 조회
	raw, ok := sCommon.CurrentTagDataMap.Load(tagCode)
	if !ok {
		sSystemLog.Errorf("태그 코드 %s 를 찾을 수 없습니다", tagCode)
		return fmt.Errorf("태그 코드 %s 를 찾을 수 없습니다", tagCode)
	}
	tag := raw.(sCommon.TagData).TagInfo

	// 2. 전역 클라이언트 맵에서 해당 네트워크 클라이언트 조회
	rawClient, ok := mcClients.Load(tag.ParentCode)
	if !ok {
		sSystemLog.Errorf("MCProtocol 클라이언트를 찾을 수 없습니다: 네트워크=%s", tag.ParentCode)
		return fmt.Errorf("MCProtocol 클라이언트를 찾을 수 없습니다: 네트워크=%s", tag.ParentCode)
	}
	client := rawClient.(*MCProtocolClient)

	// 3. 주소 파싱
	device := string(tag.Address[0])
	offset, err := strconv.Atoi(tag.Address[1:])
	if err != nil {
		sSystemLog.Errorf("태그 주소 파싱 실패: %v", err)
		return fmt.Errorf("태그 주소 파싱 실패: %v", err)
	}

	// 4. 문자열 → 바이트 변환 (지원하는 타입만 처리)
	var data []byte
	switch strings.ToLower(tag.Type) {
	case "string":
		length := sCommon.GetMCProtocolRegisterLength(tag) * 2
		data = make([]byte, length)
		copy(data, []byte(value))
		for i := len(value); i < int(length); i++ {
			data[i] = 0x00
		}
		if tag.ByteSwap {
			for i := 0; i+1 < len(data); i += 2 {
				data[i], data[i+1] = data[i+1], data[i]
			}
		}
	case "bool":
		val := byte(0x00)
		if value == "1" || strings.ToLower(value) == "true" {
			val = 0x01
		}
		data = []byte{0x00, val}
	case "int8":
		v, _ := strconv.ParseInt(value, 10, 8)
		data = []byte{0x00, byte(int8(v))}
	case "uint8":
		v, _ := strconv.ParseUint(value, 10, 8)
		data = []byte{0x00, byte(v)}
	case "int16":
		v, _ := strconv.ParseInt(value, 10, 16)
		buf := make([]byte, 2)
		binary.BigEndian.PutUint16(buf, uint16(int16(v)))
		data = buf
	case "uint16":
		v, _ := strconv.ParseUint(value, 10, 16)
		buf := make([]byte, 2)
		binary.BigEndian.PutUint16(buf, uint16(v))
		data = buf
	case "int32":
		v, _ := strconv.ParseInt(value, 10, 32)
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, uint32(int32(v)))
		data = buf
	case "uint32":
		v, _ := strconv.ParseUint(value, 10, 32)
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, uint32(v))
		data = buf
	case "float":
		f, _ := strconv.ParseFloat(value, 32)
		bits := math.Float32bits(float32(f))
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, bits)
		data = buf
	case "double":
		f, _ := strconv.ParseFloat(value, 64)
		bits := math.Float64bits(f)
		buf := make([]byte, 8)
		binary.BigEndian.PutUint64(buf, bits)
		data = buf
	default:
		sSystemLog.Errorf("지원되지 않는 태그 타입: %s", tag.Type)
		return fmt.Errorf("지원되지 않는 태그 타입: %s", tag.Type)
	}

	// 바이트 스왑 (전체 워드 단위)
	if tag.ByteSwap && len(data)%2 == 0 {
		for i := 0; i+1 < len(data); i += 2 {
			data[i], data[i+1] = data[i+1], data[i]
		}
	}

	// 5. Write 시도 (최대 10회)
	numPoints := int64(len(data) / 2)
	maxRetries := 10
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if _, err := client.client.Write(device, int64(offset), numPoints, data); err != nil {
			sSystemLog.Warnf("MCProtocol Write 실패 (시도 %d/%d): 태그=%s, 주소=%s, 값=%s, 오류=%v", attempt, maxRetries, tag.Code, tag.Address, value, err)
			lastErr = err
			time.Sleep(100 * time.Millisecond)
			continue
		} else {
			if attempt > 1 {
				sSystemLog.Infof("MCProtocol Write 재시도 %d회 후 성공: 태그=%s, 주소=%s", attempt, tag.Code, tag.Address)
			} else {
				sSystemLog.Fmt("MCProtocol Write 성공: 태그=%s, 값=%s", tag.Code, value)
			}
			// ★★★ 100ms 딜레이 추가 ★★★
			time.Sleep(100 * time.Millisecond)
			return nil
		}
	}

	// 최종 실패
	sSystemLog.Errorf("MCProtocol Write 최종 실패: 태그=%s, 주소=%s, 값=%s, 마지막 오류=%v", tag.Code, tag.Address, value, lastErr)
	return lastErr
}
