package models

import (
	"log"
	"sync"
	"time"
)

type ModelLicense struct {
	Issued     time.Time
	Expiration time.Time
	LicenseKey string
	Valid      bool
	Message    string
}

var (
	instance *ModelLicense
	once     sync.Once
)

func GetModelLicense() *ModelLicense {
	once.Do(func() {
		instance = &ModelLicense{}
	})
	return instance
}

func (m *ModelLicense) SetIssued(t time.Time) {
	m.Issued = t
	log.Printf("ModelLicense: Issued set to %v", t)
}

func (m *ModelLicense) SetExpiration(t time.Time) {
	m.Expiration = t
	log.Printf("ModelLicense: Expiration set to %v", t)
}

func (m *ModelLicense) SetLicenseKey(key string) {
	m.LicenseKey = key
	log.Printf("ModelLicense: LicenseKey set to %s", key)
}

func (m *ModelLicense) SetValid(valid bool) {
	m.Valid = valid
	log.Printf("ModelLicense: Valid set to %v", valid)
}

func (m *ModelLicense) SetMessage(msg string) {
	m.Message = msg
	log.Printf("ModelLicense: Message set to %s", msg)
}
