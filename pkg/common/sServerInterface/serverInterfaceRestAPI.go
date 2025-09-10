package sServerInterface

import (
	"encoding/json"
	"iotedge-airblowing/pkg/common/sConfig"
	"iotedge-airblowing/pkg/common/sSystemLog"
	"net/http"
	"strings"
)

func InitRESTAPI() {
	sSystemLog.Infof("REST API 서버 초기화 시작")

	siteConfig, err := sConfig.ReadSiteConfig()
	if err != nil {
		sSystemLog.Errorf("사이트 설정을 로드하지 못했습니다: %v", err)
		return
	}

	if !siteConfig.RestApiUseYN {
		sSystemLog.Infof("사이트 설정에서 REST API 사용이 비활성화됨")
		return
	}

	http.HandleFunc("/api/config/get/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "허용되지 않는 메소드", http.StatusMethodNotAllowed)
			return
		}
		// URL에서 접두사 제거 후 configType 추출
		configType := strings.TrimPrefix(r.URL.Path, "/api/config/get/")
		GetConfig(w, r, configType)
	})

	http.HandleFunc("/api/config/set/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "허용되지 않는 메소드", http.StatusMethodNotAllowed)
			return
		}
		// URL에서 접두사 제거 후 configType 추출
		configType := strings.TrimPrefix(r.URL.Path, "/api/config/set/")
		PostConfig(w, r, configType)
	})

	http.HandleFunc("/api/system/restart", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "허용되지 않는 메소드", http.StatusMethodNotAllowed)
			return
		}
		RestartService(siteConfig.ServiceName)
	})

	err = http.ListenAndServe(siteConfig.RestApiURL, nil)
	if err != nil {
		sSystemLog.Errorf("REST API 서버 실행 실패: %v", err)
		panic(err) // 또는 적절한 오류 처리
	}

	sSystemLog.Infof("REST API 초기화 성공")
}

func GetConfig(w http.ResponseWriter, r *http.Request, configType string) {
	sSystemLog.Fmt("123: %s", configType)
	sSystemLog.Fmt("123: %s", sConfig.ConfigPaths[configType])
	configPath, ok := sConfig.ConfigPaths[configType]
	if !ok {
		sSystemLog.Fmt("321: %s", configPath)
		http.Error(w, "잘못된 설정 유형이 요청됨", http.StatusBadRequest)
		sSystemLog.Errorf("잘못된 설정 유형이 요청됨: %v", http.StatusBadRequest)
		sSystemLog.Fmt("잘못된 설정 유형이 요청됨: %v", http.StatusBadRequest)
		return
	}
	data, err := sConfig.ReadFile(configPath)
	if err != nil {
		http.Error(w, "설정 파일을 읽지 못했습니다: "+err.Error(), http.StatusInternalServerError)
		sSystemLog.Errorf("설정 파일을 읽지 못했습니다: %v", http.StatusInternalServerError)
		sSystemLog.Fmt("설정 파일을 읽지 못했습니다: %v", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func PostConfig(w http.ResponseWriter, r *http.Request, configType string) {
	configPath, ok := sConfig.ConfigPaths[configType]
	if !ok {
		http.Error(w, "잘못된 설정 유형이 요청됨", http.StatusBadRequest)
		sSystemLog.Errorf("잘못된 설정 유형이 요청됨: %v", http.StatusBadRequest)
		sSystemLog.Fmt("잘못된 설정 유형이 요청됨: %v", http.StatusBadRequest)
		return
	}
	var configData json.RawMessage
	err := json.NewDecoder(r.Body).Decode(&configData)
	if err != nil {
		http.Error(w, "잘못된 JSON 데이터: "+err.Error(), http.StatusBadRequest)
		sSystemLog.Errorf("잘못된 JSON 데이터: %v", http.StatusBadRequest)
		sSystemLog.Fmt("잘못된 JSON 데이터: %v", http.StatusBadRequest)
		return
	}
	if err := sConfig.WriteFile(configPath, configData); err != nil {
		http.Error(w, "구성 파일을 쓰지 못했습니다: "+err.Error(), http.StatusInternalServerError)
		sSystemLog.Errorf("구성 파일을 쓰지 못했습니다: %v", http.StatusInternalServerError)
		sSystemLog.Fmt("구성 파일을 쓰지 못했습니다: %v", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
