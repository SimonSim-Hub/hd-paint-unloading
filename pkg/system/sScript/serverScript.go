package sScript

import (
	"database/sql"
	"iotedge-unloading/pkg/common/sSystemLog"     // 시스템 로그 출력용 패키지
	"iotedge-unloading/pkg/communication/sCommon" // 공유되는 태그 데이터가 저장된 맵
	"iotedge-unloading/pkg/communication/sMcProtocol"
	"iotedge-unloading/pkg/communication/sModbus"
	"iotedge-unloading/pkg/database/sPostgreSQL"
	"strconv"
	"strings"
	"time"
)

var lastWatchedValues = map[string]string{}

func InitServerScript() {
	// ⏱️ 1초 딜레이
	time.Sleep(1 * time.Second)

	dbConfig := sPostgreSQL.DBConfig{
		Host:     "localhost",
		Port:     "5432",
		User:     "postgres",
		Password: "welcome1!",
		DBName:   "postgres",
		SSLMode:  "disable",
	}

	var clientDB *sql.DB // 외부에 선언

	// ✅ 별도 고루틴에서 DB 연결 (무한 재시도)
	go func() {
		clientDB = sPostgreSQL.NewDBClient(dbConfig)
		sSystemLog.Fmt("클라이언트 DB 연결 성공")
	}()

	// PLC 인터페이스
	// MCProtocol Write 워커 시작
	sMcProtocol.StartMCWriteWorker()

	go func() {
		for {
			if clientDB != nil {
				break
			}
			sSystemLog.Fmt("DB 연결 대기 중...")
			time.Sleep(500 * time.Millisecond)
		}

		// 연결되었을 때 감시 루프 시작
		for {
			onUnLoadingRfidDataChanged("T000001", clientDB)
			onUnLoadingPlcInterface("T000002", clientDB)
			onUnLoadingMesInterface("T000003", clientDB) // 6->3
			time.Sleep(100 * time.Millisecond)
		}
	}()
}

// watchTags - 특정 태그들의 값 변화를 감지하고 조건에 맞게 로그를 출력하는 함수
func onUnLoadingRfidDataChanged(code string, clientDB *sql.DB) {
	raw, ok := sCommon.CurrentTagDataMap.Load(code)
	if !ok {
		sSystemLog.Fmt("🔍 [%s] 태그 데이터 없음 - 감시 중단", code)
		return
	}

	currentValue := raw.(sCommon.TagData).Value
	currStr := stringify(currentValue)

	// 🔹 공백 제거 먼저 실행
	currStr = sanitizeString(currStr)

	lastStr := lastWatchedValues[code]
	lastWatchedValues[code] = currStr

	if currStr == lastStr {
		return
	}

	sSystemLog.Infof("📡 [%s] RFID 변화 감지 → 이전: [%s] → 현재: [%s]", code, lastStr, currStr)

	// RFID 데이터 파싱
	var hangerNo, productCode, lotNo, serialNo, productType string

	if strings.Contains(currStr, "%") {
		// % 구분자가 있는 경우
		parts := strings.Split(currStr, "%")
		if len(parts) == 5 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
			lotNo = strings.TrimSpace(parts[2])
			serialNo = strings.TrimSpace(parts[3])
			productType = strings.TrimSpace(parts[4])
			sSystemLog.Infof("🔍 파싱 성공 (5 파트) → 행거:%s, 제품:%s, 롯트:%s, 시리얼:%s, 제품코드:%s", hangerNo, productCode, lotNo, serialNo, productType)
		} else if len(parts) == 4 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
			lotNo = strings.TrimSpace(parts[2])
			serialNo = strings.TrimSpace(parts[3])
			productType = "Error"
			sSystemLog.Infof("🔍 파싱 성공 (4 파트) → 행거:%s, 제품:%s, 롯트:%s, 시리얼:%s", hangerNo, productCode, lotNo, serialNo)
		} else if len(parts) == 3 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
			lotNo = strings.TrimSpace(parts[2])
			productType = "Motor"
			sSystemLog.Infof("🔍 파싱 성공 (3 파트) → 행거:%s, 제품:%s, 롯트:(없음), 시리얼:%s", hangerNo, productCode, serialNo)
		} else {
			sSystemLog.Warnf("⚠️ [%s] RFID 포맷 오류 (잘못된 구분자 수): %q", code, currStr)
			return
		}

		// 길이 조건: 3 이상인 자리인 경우만 INSERT
		// RFID 데이터가 있는 경우로 MES 인터페이스 테이블에 데이터 저장
		if len(parts) >= 3 {

			/*	임시로 마킹 1번 안테나 보는 로직으로 수정
				lotId = productCode + "%" + lotNo

				err := insertMesUnloadingHistory(clientDB, productType, lotId, hangerNo)
				if err != nil {
					sSystemLog.Errorf("insertMesUnloadingHistory: insert 실패 (%s)", currStr)
				}
			*/
		}
	} else {
		// % 없이 단일 숫자만 들어온 경우
		hangerNo = strings.TrimSpace(currStr)
		productCode = ""
		lotNo = ""
		serialNo = ""
		sSystemLog.Infof("🔍 단일값 입력 감지 → 행거:%s (기타 정보 없음)", hangerNo)
	}

	// 출력 로그
	sSystemLog.Fmt("📤 [UNLOADING 처리 시작]")
	sSystemLog.Fmt("  └─ 행거번호:     %s", hangerNo)
	sSystemLog.Fmt("  └─ 제품코드:     %s", productCode)
	sSystemLog.Fmt("  └─ 롯트번호:     %s", lotNo)
	sSystemLog.Fmt("  └─ 시리얼넘버:  %s", serialNo)

	// 🎯 T000001 데이터 저장
	insertIotedgePaingRfidHistory(clientDB, hangerNo, productCode, lotNo, serialNo, 16)
}

// RFID 데이터 저장 함수 (중복 체크 후 실행)
func insertIotedgePaingRfidHistory(clientDB *sql.DB, hangerNo, productCode, lotNo, serialNo string, processStep int) {
	// 중복 체크
	if checkDuplicateData(clientDB, hangerNo, productCode, lotNo, serialNo, processStep) {
		sSystemLog.Fmt("⚠️ 이미 처리된 데이터: 행거번호=%s, 제품코드=%s, 롯트번호=%s, 시리얼넘버=%s, 프로세스 스텝=%d",
			hangerNo, productCode, lotNo, serialNo, processStep)
		return
	}

	// 중복이 없으면 데이터 저장
	query := `
        INSERT INTO public.iotedge_paint_rfid_history 
        (otime, hanger_no, lot_no, product_code, sequence_no, process_step, is_active)
        VALUES (NOW(), $1, $2, $3, $4, $5, false)
    `

	_, err := clientDB.Exec(query, hangerNo, lotNo, productCode, serialNo, processStep)
	if err != nil {
		sSystemLog.Errorf("❌ RFID 데이터 삽입 오류: %v", err)
	} else {
		sSystemLog.Fmt("✅ RFID 데이터 저장 완료: 행거번호=%s, 제품코드=%s, 롯트번호=%s, 시리얼넘버=%s, 프로세스 스텝=%d",
			hangerNo, productCode, lotNo, serialNo, processStep)
	}

	updateInactiveStatus(clientDB, hangerNo, productCode, lotNo, serialNo)
}

// 중복 데이터 확인 함수
func checkDuplicateData(clientDB *sql.DB, hangerNo, productCode, lotNo, serialNo string, processStep int) bool {
	query := `
        SELECT EXISTS (
            SELECT 1 FROM public.iotedge_paint_rfid_history 
            WHERE hanger_no = $1 AND product_code = $2 
            AND lot_no = $3 AND sequence_no = $4 AND process_step = $5
        )
    `

	var exists bool
	err := clientDB.QueryRow(query, hangerNo, productCode, lotNo, serialNo, processStep).Scan(&exists)
	if err != nil {
		sSystemLog.Errorf("❌ 중복 체크 오류: %v", err)
		return false
	}

	return exists
}

// 특정 조건의 데이터에서 process_step = 1인 항목의 is_active 값을 false로 업데이트하는 함수
func updateInactiveStatus(clientDB *sql.DB, hangerNo, productCode, lotNo, serialNo string) {
	var otime time.Time

	// Step 1: 먼저 조회하여 기준이 될 otime 값을 가져오기
	querySelect := `
        SELECT otime FROM public.iotedge_paint_rfid_history
        WHERE hanger_no = $1 AND product_code = $2
        AND lot_no = $3 AND sequence_no = $4 AND process_step = 1
        ORDER BY otime ASC LIMIT 1
    `

	err := clientDB.QueryRow(querySelect, hangerNo, productCode, lotNo, serialNo).Scan(&otime)
	if err != nil {
		if err == sql.ErrNoRows {
			sSystemLog.Fmt("⚠️ 업데이트할 데이터 없음: 행거번호=%s, 제품코드=%s, 롯트번호=%s, 시리얼넘버=%s",
				hangerNo, productCode, lotNo, serialNo)
		} else {
			sSystemLog.Errorf("❌ otime 조회 오류: %v", err)
		}
		return
	}

	// Step 2: 조회된 otime과 같거나 빠른 데이터들의 is_active 값을 false로 업데이트
	queryUpdate := `
        UPDATE public.iotedge_paint_rfid_history
        SET is_active = false,
            inactive_time = NOW()
        WHERE process_step = 1
        AND otime <= $1
    `

	result, err := clientDB.Exec(queryUpdate, otime)
	if err != nil {
		sSystemLog.Errorf("❌ is_active 업데이트 오류: %v", err)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected > 0 {
		sSystemLog.Fmt("✅ is_active 업데이트 완료 (%d 개 변경됨): 행거번호=%s, 제품코드=%s, 롯트번호=%s, 시리얼넘버=%s, 기준 otime=%v",
			rowsAffected, hangerNo, productCode, lotNo, serialNo, otime)
	} else {
		sSystemLog.Fmt("⚠️ 업데이트할 데이터 없음: 행거번호=%s, 제품코드=%s, 롯트번호=%s, 시리얼넘버=%s, 기준 otime=%v",
			hangerNo, productCode, lotNo, serialNo, otime)
	}
}

func onUnLoadingPlcInterface(code string, clientDB *sql.DB) {
	raw, ok := sCommon.CurrentTagDataMap.Load(code)
	if !ok {
		sSystemLog.Infof("🔍 [%s] 태그 데이터 없음 - 감시 중단", code)
		return
	}

	currentValue := raw.(sCommon.TagData).Value
	currStr := stringify(currentValue)

	// 🔹 공백 제거 먼저 실행
	currStr = sanitizeString(currStr)

	lastStr := lastWatchedValues[code]
	lastWatchedValues[code] = currStr

	if currStr == "" || currStr == lastStr {
		return
	}

	// RFID 데이터 파싱
	var hangerNo, productCode string

	if strings.Contains(currStr, "%") {
		// % 구분자가 있는 경우
		parts := strings.Split(currStr, "%")
		if len(parts) == 5 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
		} else if len(parts) == 4 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
		} else if len(parts) == 3 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
		} else {
			return
		}
	} else {
		hangerNo = currStr
		productCode = ""
	}

	getUnloadingPlcInterfaceData(hangerNo, productCode, clientDB)
}

func getUnloadingPlcInterfaceData(hangerNo, productCode string, clientDB *sql.DB) {
	unloadingNo := "200"

	query := `
	SELECT unloading_no
	FROM public.iotedge_paint_rfid_master
	WHERE product_code = $1
`

	row := clientDB.QueryRow(query, productCode)

	err := row.Scan(&unloadingNo)
	if err != nil {
		sSystemLog.Warnf("⚠️ RFID 마스터 조회 실패: product_code=%s, 오류=%v", productCode, err)
	} else {
		sSystemLog.Infof("✅ 언로딩 인터페이스 조회 성공: hanger_no=%s, product_code=%s, loading_no=%s", hangerNo, productCode, unloadingNo)
	}

	WriteHmiPaintRfidData(hangerNo, unloadingNo)
}

func WriteHmiPaintRfidData(
	hangerNo, unloadingNo string,
) {
	// PLC 인터페이스
	sMcProtocol.EnqueueMCWrite("T000005", hangerNo)    // 3->5
	sMcProtocol.EnqueueMCWrite("T000006", unloadingNo) // 4->6

	sSystemLog.Infof("###### 언로딩 PLC 인터페이스 데이터 hangerNo : %s ", hangerNo)
	sSystemLog.Infof("###### 언로딩 PLC 인터페이스 데이터 unloadingNo : %s ", unloadingNo)

	type TagWrite struct {
		Code  string
		Value string
	}

	// 5->4
	tags := []TagWrite{
		{"T000004", unloadingNo},
	}

	var failed []string

	for _, tag := range tags {
		err := sModbus.WriteModbusTagValue(tag.Code, tag.Value)
		if err != nil {
			sSystemLog.Errorf("❌ HMI 태그 쓰기 실패: 태그=%s, 값=%s, 오류=%v", tag.Code, tag.Value, err)
			failed = append(failed, tag.Code)
		} else {
			sSystemLog.Infof("✅ HMI 태그 쓰기 완료: 태그=%s, 값=%s", tag.Code, tag.Value)
		}
	}

	if len(failed) > 0 {
		sSystemLog.Warnf("⚠️ 총 %d개 태그 쓰기 실패: %v", len(failed), failed)
	} else {
		sSystemLog.Infof("🎉 HMI 태그 전체 쓰기 성공 (총 %d개)", len(tags))
	}
}

func onUnLoadingMesInterface(code string, clientDB *sql.DB) {
	raw, ok := sCommon.CurrentTagDataMap.Load(code)
	if !ok {
		sSystemLog.Fmt("🔍 [%s] 태그 데이터 없음 - 감시 중단", code)
		return
	}

	currentValue := raw.(sCommon.TagData).Value
	currStr := stringify(currentValue)

	// 🔹 공백 제거 먼저 실행
	currStr = sanitizeString(currStr)

	lastStr := lastWatchedValues[code]
	lastWatchedValues[code] = currStr

	if currStr == lastStr {
		return
	}

	// RFID 데이터 파싱
	var hangerNo, productCode, lotNo, serialNo, productType, lotId string

	if strings.Contains(currStr, "%") {
		// % 구분자가 있는 경우
		parts := strings.Split(currStr, "%")
		if len(parts) == 5 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
			lotNo = strings.TrimSpace(parts[2])
			serialNo = strings.TrimSpace(parts[3])
			productType = strings.TrimSpace(parts[4])
			sSystemLog.Infof("🔍 파싱 성공 (5 파트) → 행거:%s, 제품:%s, 롯트:%s, 시리얼:%s, 제품코드:%s", hangerNo, productCode, lotNo, serialNo, productType)
		} else if len(parts) == 4 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
			lotNo = strings.TrimSpace(parts[2])
			serialNo = strings.TrimSpace(parts[3])
			productType = "Error"
			sSystemLog.Infof("🔍 파싱 성공 (4 파트) → 행거:%s, 제품:%s, 롯트:%s, 시리얼:%s", hangerNo, productCode, lotNo, serialNo)
		} else if len(parts) == 3 {
			hangerNo = strings.TrimSpace(strings.TrimSuffix(parts[0], "LOT"))
			productCode = strings.TrimSpace(parts[1])
			lotNo = strings.TrimSpace(parts[2])
			productType = "Motor"
			sSystemLog.Infof("🔍 파싱 성공 (3 파트) → 행거:%s, 제품:%s, 롯트:(없음), 시리얼:%s", hangerNo, productCode, serialNo)
		} else {
			sSystemLog.Warnf("⚠️ [%s] RFID 포맷 오류 (잘못된 구분자 수): %q", code, currStr)
			return
		}

		// 길이 조건: 3 이상인 자리인 경우만 INSERT
		// RFID 데이터가 있는 경우로 MES 인터페이스 테이블에 데이터 저장
		if len(parts) >= 3 {
			lotId = productCode + "%" + lotNo

			err := insertMesUnloadingHistory(clientDB, productType, lotId, hangerNo)
			if err != nil {
				sSystemLog.Errorf("insertMesUnloadingHistory: insert 실패 (%s)", currStr)
			}

			iStatus := "0"
			aText := "[" + hangerNo + "] " + productCode + "%" + lotNo + " 정상 처리 되었습니다."

			logPaintRfidMasterDetail(clientDB, productCode, lotNo, serialNo, hangerNo, iStatus, aText, currStr)
		}
	} else {
		WriteHmiPaintRfidUnloadingHmiData(
			currStr,
			"-",
			"-",
			"-",
			"-",
			"-",
			"-",
			"-",
			"-",
			"0",
			"-",
			"-",
		)
	}
}

func insertMesUnloadingHistory(clientDB *sql.DB, productType, lotID, hangerNo string) error {
	// INSERT 쿼리 (otime은 now()로 처리)
	query := `
		INSERT INTO public.iotedge_paint_rfid_mes_unloading_history (
			otime, hanger_no, product_type, lot_id
		) VALUES (now(), $1, $2, $3)
	`

	// 실행
	_, err := clientDB.Exec(query, hangerNo, productType, lotID)
	if err != nil {
		sSystemLog.Errorf("RFID 행거 MES 이력 INSERT 실패 - hanger_no: %s, product_type: %s, lot_id: %s, 에러: %v",
			hangerNo, productType, lotID, err)
	} else {
		sSystemLog.Infof("RFID 행거 MES 이력 INSERT 성공 - hanger_no: %s, product_type: %s, lot_id: %s",
			hangerNo, productType, lotID)
	}

	return err
}

// stringify - 다양한 타입을 문자열로 변환하는 유틸 함수
func stringify(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case uint:
		return strconv.FormatUint(uint64(val), 10)
	case uint8:
		return strconv.FormatUint(uint64(val), 10)
	case uint16:
		return strconv.FormatUint(uint64(val), 10)
	case uint32:
		return strconv.FormatUint(uint64(val), 10)
	case uint64:
		return strconv.FormatUint(val, 10)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	default:
		return ""
	}
}

func sanitizeString(s string) string {
	// 널문자, 제어문자 포함 모든 비가시 문자 제거
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1 // 제어문자 제거
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// HMI 로직 추가 ***********************************************************************************************************************
func logPaintRfidMasterDetail(clientDB *sql.DB, productCode, lotNo, sequence, hangerNo, iStatus, aText, currStr string) {
	query := `
		SELECT 
			COALESCE(product_name, '') AS product_name,
			COALESCE(product_group, '') AS product_group,
			product_code,
			COALESCE(product_type, '') AS product_type,
			COALESCE(assembly_line, '') AS assembly_line,
			COALESCE(capacity_ton, '') AS capacity_ton,
			loading_no
		FROM public.iotedge_paint_rfid_master
		WHERE product_code = $1
	`

	row := clientDB.QueryRow(query, productCode)

	var (
		productName, productGroup, productCodeOut, productTypeOut string
		assemblyLine, capacityTon, loadingNo                      string
	)

	err := row.Scan(
		&productName, &productGroup, &productCodeOut, &productTypeOut,
		&assemblyLine, &capacityTon, &loadingNo,
	)

	if err != nil {
		sSystemLog.Warnf("⚠️ RFID 마스터 조회 실패: product_code=%s, 오류=%v", productCode, err)

		loadingNo = "200"

		if iStatus == "0" {
			iStatus = "2"
			aText = "기준정보 조회에 실패했습니다.\n관리자에게 문의 하세요."
		}
	}

	WriteHmiPaintRfidUnloadingHmiData(
		hangerNo,
		productGroup,
		productName,
		capacityTon,
		assemblyLine,
		productCodeOut,
		loadingNo,
		lotNo,
		sequence,
		iStatus,
		aText,
		currStr,
	)
}

// WriteHmiPaintRfidUnloadingHmiData - HMI 태그 일괄 전송 함수 (에러 리턴 없이 로그 처리만)
func WriteHmiPaintRfidUnloadingHmiData(
	hangerNo string,
	productGroup string,
	productName string,
	capacityTon string,
	assemblyLine string,
	productCodeOut string,
	loadingNo string,
	lotNo string,
	sequence string,
	iStatus string,
	aText string,
	rfidData string,
) {
	type TagWrite struct {
		Code  string
		Value string
	}

	tags := []TagWrite{
		{"T000007", productName},
		{"T000008", productGroup},
		{"T000009", productCodeOut},
		{"T000010", lotNo},
		{"T000011", sequence},
		{"T000012", assemblyLine},
		{"T000013", capacityTon},
		{"T000014", hangerNo},
		{"T000015", loadingNo},
		{"T000019", iStatus},
		{"T000020", aText},
		{"T000021", rfidData},
	}

	var failed []string

	for _, tag := range tags {
		err := sModbus.WriteModbusTagValue(tag.Code, tag.Value)
		if err != nil {
			sSystemLog.Errorf("❌ HMI 태그 쓰기 실패: 태그=%s, 값=%s, 오류=%v", tag.Code, tag.Value, err)
			failed = append(failed, tag.Code)
		} else {
			sSystemLog.Infof("✅ HMI 태그 쓰기 완료: 태그=%s, 값=%s", tag.Code, tag.Value)
		}
	}

	if len(failed) > 0 {
		sSystemLog.Warnf("⚠️ 총 %d개 태그 쓰기 실패: %v", len(failed), failed)
	} else {
		sSystemLog.Infof("🎉 HMI 태그 전체 쓰기 성공 (총 %d개)", len(tags))
	}
}
