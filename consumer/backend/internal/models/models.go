package models

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	Temperature *float64  `json:"temperature,omitempty"`
}

type ModelInfo struct {
	Name   string `json:"name"`
	Digest string `json:"digest,omitempty"`
	Size   int64  `json:"size,omitempty"`
}

type ModelDownloadRequest struct {
	Bucket     string `json:"bucket"`
	ModelKey   string `json:"model_key"`
	DatakeyKey string `json:"datakey_key"`
	KMSKeyID   string `json:"kms_key_id"`
}

type ModelUploadRequest struct {
	ModelPath string `json:"model_path"`
	Bucket    string `json:"bucket"`
	KMSKeyID  string `json:"kms_key_id"`
}

type ModelLoadRequest struct {
	ModelPath string `json:"model_path"`
	ModelName string `json:"model_name"`
}

type ModelProcessRequest struct {
	ModelName    string `json:"model_name"`
	HFRepo       string `json:"hf_repo"`
	KMSKeyID     string `json:"kms_key_id"`
	Bucket       string `json:"bucket"`
	S3Path       string `json:"s3_path"`
	CreateBucket bool   `json:"create_bucket"`
}

type KMSPolicyRequest struct {
	Policy string `json:"policy"`
}

type AttestationDocument struct {
	ModuleID         string            `json:"module_id"`
	Timestamp        int64             `json:"timestamp"`
	Digest           string            `json:"digest"`
	PCRs             map[string]string `json:"pcrs"`
	Certificate      string            `json:"certificate"`
	CABundle         []string          `json:"cabundle"`
	PublicKey        string            `json:"public_key"`
	UserData         string            `json:"user_data,omitempty"`
	Nonce            string            `json:"nonce,omitempty"`
	CertificateChain []CertificateInfo `json:"certificate_chain,omitempty"`
}

type CertificateInfo struct {
	Name             string `json:"name"`
	Subject          string `json:"subject"`
	Issuer           string `json:"issuer"`
	NotBefore        string `json:"not_before"`
	NotAfter         string `json:"not_after"`
	KeyUsage         string `json:"key_usage,omitempty"`
	BasicConstraints string `json:"basic_constraints,omitempty"`
	PEM              string `json:"pem"`
}

type TPMStatus struct {
	TPMAvailable         bool   `json:"tpm_available"`
	DevicePath           string `json:"device_path"`
	CommunicationTest    string `json:"communication_test"`
	NSMVendorCommandTest string `json:"nsm_vendor_command_test"`
}

type TEEEnvironment struct {
	Status           string                 `json:"status"`
	InstanceIdentity map[string]interface{} `json:"instance_identity"`
	IAMInfo          map[string]interface{} `json:"iam_info,omitempty"`
	InstanceType     string                 `json:"instance_type"`
	AccountID        string                 `json:"account_id"`
	Region           string                 `json:"region"`
	AvailabilityZone string                 `json:"availability_zone"`
	InstanceID       string                 `json:"instance_id"`
	ImageID          string                 `json:"image_id"`
	Architecture     string                 `json:"architecture"`
}

type GPUInfo struct {
	Status   string    `json:"status"`
	GPUCount int       `json:"gpu_count,omitempty"`
	GPUs     []GPUData `json:"gpus,omitempty"`
	Message  string    `json:"message,omitempty"`
}

type GPUData struct {
	GPUID                    int    `json:"gpu_id"`
	Name                     string `json:"name"`
	DriverVersion            string `json:"driver_version"`
	CUDAVersion              string `json:"cuda_version"`
	MemoryTotalMB            string `json:"memory_total_mb"`
	MemoryUsedMB             string `json:"memory_used_mb"`
	MemoryFreeMB             string `json:"memory_free_mb"`
	TemperatureC             string `json:"temperature_c"`
	PowerDrawW               string `json:"power_draw_w"`
	PowerLimitW              string `json:"power_limit_w"`
	UtilizationGPUPercent    string `json:"utilization_gpu_percent"`
	UtilizationMemoryPercent string `json:"utilization_memory_percent"`
	PCIBusID                 string `json:"pci_bus_id"`
	UUID                     string `json:"uuid"`
}

type WebSocketMessage struct {
	Type       string                 `json:"type"`
	Step       int                    `json:"step,omitempty"`
	SubStep    string                 `json:"sub_step,omitempty"`
	Progress   float64                `json:"progress,omitempty"`
	Message    string                 `json:"message,omitempty"`
	Result     map[string]interface{} `json:"result,omitempty"`
	Downloaded int64                  `json:"downloaded,omitempty"`
	Total      int64                  `json:"total,omitempty"`
	Uploaded   int64                  `json:"uploaded,omitempty"`
}
