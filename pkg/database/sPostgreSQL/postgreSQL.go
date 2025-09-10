package sPostgreSQL

import (
	"database/sql"
	"fmt"
	_ "github.com/lib/pq" // PostgreSQL 드라이버 임포트
	"iotedge-unloading/pkg/common/sSystemLog"
	"time"
)

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

// NewDBClient 함수는 주어진 DBConfig를 사용하여 데이터베이스 클라이언트를 생성하고 초기화합니다.
func NewDBClient(dbConfig DBConfig) *sql.DB {
	connectionString := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		dbConfig.Host, dbConfig.Port, dbConfig.User, dbConfig.Password, dbConfig.DBName, dbConfig.SSLMode,
	)

	var db *sql.DB
	var err error

	for {
		db, err = sql.Open("postgres", connectionString)
		if err != nil {
			sSystemLog.Errorf("[PostgreSQL] DB 오픈 실패. 재시도 중... 오류: %v", err)
			time.Sleep(1 * time.Second)
			continue
		}

		err = db.Ping()
		if err != nil {
			sSystemLog.Errorf("[PostgreSQL] DB 핑 실패. 재시도 중... 오류: %v", err)
			db.Close()
			time.Sleep(1 * time.Second)
			continue
		}

		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(25)
		db.SetConnMaxLifetime(5 * time.Minute)

		sSystemLog.Infof("[PostgreSQL] DB 연결 성공: %s:%s/%s", dbConfig.Host, dbConfig.Port, dbConfig.DBName)
		break
	}

	return db
}

// 외부에서 만든 *sql.DB를 받아 테이블만 확인/생성
func CreateTable(db *sql.DB, tableName string, queryString string) error {
	var exists sql.NullString
	query := fmt.Sprintf("SELECT to_regclass('public.%s');", tableName)
	err := db.QueryRow(query).Scan(&exists)
	if err != nil {
		return fmt.Errorf("테이블 존재 여부 확인 실패: %v", err)
	}

	if exists.Valid && exists.String == tableName {
		return nil // 테이블이 이미 존재함
	}

	_, err = db.Exec(queryString)
	if err != nil {
		return fmt.Errorf("테이블 생성 실패: %v", err)
	}

	return nil
}

func checkAndCreateTable(db *sql.DB, tableName string, queryString string) error {
	var exists sql.NullString
	query := fmt.Sprintf("SELECT to_regclass('public.%s');", tableName)
	err := db.QueryRow(query).Scan(&exists)
	if err != nil {
		return fmt.Errorf("테이블이 존재하는지 확인하는 동안 오류가 발생했습니다.: %v", err)
	}

	// 테이블이 이미 존재하면 아무것도 하지 않음
	if exists.Valid && exists.String == tableName {
		return nil
	}

	// 테이블 생성 쿼리 실행
	_, err = db.Exec(queryString)
	if err != nil {
		return fmt.Errorf("테이블을 만드는 중 오류가 발생했습니다. '%s': %v", tableName, err)
	}

	return nil
}
