package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"nitrotpm-backend/internal/models"
	"nitrotpm-backend/internal/tpm"

	"github.com/gin-gonic/gin"
)

type TPMHandler struct {
	tpmClient *tpm.Client
}

func NewTPMHandler() *TPMHandler {
	log.Printf("Initializing TPM handler")
	return &TPMHandler{
		tpmClient: tpm.NewClient(""),
	}
}

func (h *TPMHandler) GetTEEEnvironment(c *gin.Context) {
	log.Printf("Fetching TEE environment information")
	// Get IMDSv2 token
	req, _ := http.NewRequest("PUT", "http://169.254.169.254/latest/api/token", strings.NewReader("21600"))
	req.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")

	client := &http.Client{}
	tokenResp, err := client.Do(req)
	if err != nil {
		log.Printf("Failed to get IMDS token: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get IMDS token: %v", err)})
		return
	}
	defer tokenResp.Body.Close()

	if tokenResp.StatusCode != http.StatusOK {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get IMDS token"})
		return
	}

	tokenBytes := make([]byte, 1024)
	n, _ := tokenResp.Body.Read(tokenBytes)
	token := string(tokenBytes[:n])

	// Get instance identity document
	req, _ = http.NewRequest("GET", "http://169.254.169.254/latest/dynamic/instance-identity/document", nil)
	req.Header.Set("X-aws-ec2-metadata-token", token)

	identityResp, err := client.Do(req)
	if err != nil {
		log.Printf("Failed to get instance identity: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get instance identity: %v", err)})
		return
	}
	defer identityResp.Body.Close()

	var identityDoc map[string]interface{}
	if err := json.NewDecoder(identityResp.Body).Decode(&identityDoc); err != nil {
		log.Printf("Failed to parse identity document: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse identity document"})
		return
	}

	// Get IAM info (optional)
	var iamInfo map[string]interface{}
	req, _ = http.NewRequest("GET", "http://169.254.169.254/latest/meta-data/iam/info", nil)
	req.Header.Set("X-aws-ec2-metadata-token", token)

	if iamResp, err := client.Do(req); err == nil && iamResp.StatusCode == http.StatusOK {
		json.NewDecoder(iamResp.Body).Decode(&iamInfo)
		iamResp.Body.Close()
	}

	// Get instance type
	req, _ = http.NewRequest("GET", "http://169.254.169.254/latest/meta-data/instance-type", nil)
	req.Header.Set("X-aws-ec2-metadata-token", token)

	instanceTypeResp, err := client.Do(req)
	instanceType := "unknown"
	if err == nil && instanceTypeResp.StatusCode == http.StatusOK {
		typeBytes := make([]byte, 256)
		n, _ := instanceTypeResp.Body.Read(typeBytes)
		instanceType = string(typeBytes[:n])
		instanceTypeResp.Body.Close()
	}

	result := models.TEEEnvironment{
		Status:           "success",
		InstanceIdentity: identityDoc,
		IAMInfo:          iamInfo,
		InstanceType:     instanceType,
		AccountID:        getString(identityDoc, "accountId"),
		Region:           getString(identityDoc, "region"),
		AvailabilityZone: getString(identityDoc, "availabilityZone"),
		InstanceID:       getString(identityDoc, "instanceId"),
		ImageID:          getString(identityDoc, "imageId"),
		Architecture:     getString(identityDoc, "architecture"),
	}

	log.Printf("TEE environment fetched successfully (Instance: %s, Region: %s)", result.InstanceID, result.Region)
	c.JSON(http.StatusOK, result)
}

func (h *TPMHandler) GetGPUInfo(c *gin.Context) {
	log.Printf("Fetching GPU information")

	if os.Getenv("ENVIRONMENT") == "dev" {
		log.Printf("Dev mode: returning mock GPU information")
		c.JSON(http.StatusOK, getMockGPUInfo())
		return
	}

	cmd := exec.Command("nvidia-smi",
		"--query-gpu=name,driver_version,memory.total,memory.used,memory.free,temperature.gpu,power.draw,power.limit,utilization.gpu,utilization.memory,pci.bus_id,uuid",
		"--format=csv,noheader,nounits")

	output, err := cmd.Output()
	if err != nil {
		log.Printf("Failed to get GPU info: %v", err)
		if _, ok := err.(*exec.ExitError); ok {
			c.JSON(http.StatusOK, models.GPUInfo{
				Status:  "error",
				Message: fmt.Sprintf("nvidia-smi command failed: %v", err),
			})
		} else {
			c.JSON(http.StatusOK, models.GPUInfo{
				Status:  "error",
				Message: "nvidia-smi not found - GPU drivers may not be installed",
			})
		}
		return
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var gpus []models.GPUData

	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		values := strings.Split(line, ",")
		if len(values) >= 12 {
			gpu := models.GPUData{
				GPUID:                    i,
				Name:                     strings.TrimSpace(values[0]),
				DriverVersion:            strings.TrimSpace(values[1]),
				CUDAVersion:              "N/A",
				MemoryTotalMB:            strings.TrimSpace(values[2]),
				MemoryUsedMB:             strings.TrimSpace(values[3]),
				MemoryFreeMB:             strings.TrimSpace(values[4]),
				TemperatureC:             strings.TrimSpace(values[5]),
				PowerDrawW:               strings.TrimSpace(values[6]),
				PowerLimitW:              strings.TrimSpace(values[7]),
				UtilizationGPUPercent:    strings.TrimSpace(values[8]),
				UtilizationMemoryPercent: strings.TrimSpace(values[9]),
				PCIBusID:                 strings.TrimSpace(values[10]),
				UUID:                     strings.TrimSpace(values[11]),
			}
			gpus = append(gpus, gpu)
		}
	}

	result := models.GPUInfo{
		Status:   "success",
		GPUCount: len(gpus),
		GPUs:     gpus,
	}

	log.Printf("GPU information fetched successfully (GPU count: %d)", len(gpus))
	c.JSON(http.StatusOK, result)
}

func (h *TPMHandler) GetAttestation(c *gin.Context) {
	log.Printf("Attestation requested")
	nonce := c.Query("nonce")

	var nonceBytes []byte
	if nonce != "" {
		nonceBytes = []byte(nonce)
	}

	docBytes, err := h.tpmClient.GetAttestationDocument(nil, nonceBytes, nil)
	if err != nil {
		log.Printf("Failed to get attestation document: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get attestation document: %v", err)})
		return
	}

	parsedDoc, err := tpm.ParseAttestationDocument(docBytes)
	if err != nil {
		log.Printf("Failed to parse attestation document: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to parse attestation document: %v", err)})
		return
	}

	validation, err := tpm.VerifyCertificateChain(parsedDoc, docBytes)
	if err != nil {
		log.Printf("Failed to verify certificate chain: %v", err)
		models.GetModelLicense().SetValid(false)
		models.GetModelLicense().SetMessage("Unable to verify valid environment, model access disabled")
		c.JSON(http.StatusOK, gin.H{"error": fmt.Sprintf("Failed to verify certificate chain: %v, disabling model", err)})
		return
	}
	result := map[string]interface{}{
		"status":               "success",
		"attestation_document": parsedDoc,
		"validation":           validation,
	}

	log.Printf("Attestation document generated and parsed successfully")
	c.JSON(http.StatusOK, result)
}

func getMockGPUInfo() models.GPUInfo {
	return models.GPUInfo{
		Status:   "success",
		GPUCount: 1,
		GPUs: []models.GPUData{
			{
				GPUID:                    0,
				Name:                     "NVIDIA A10G",
				DriverVersion:            "535.104.05",
				CUDAVersion:              "12.2",
				MemoryTotalMB:            "24576",
				MemoryUsedMB:             "1024",
				MemoryFreeMB:             "23552",
				TemperatureC:             "45",
				PowerDrawW:               "75.5",
				PowerLimitW:              "300",
				UtilizationGPUPercent:    "15",
				UtilizationMemoryPercent: "8",
				PCIBusID:                 "00000000:00:1E.0",
				UUID:                     "GPU-12345678-1234-1234-1234-123456789abc",
			},
		},
	}
}
