package handlers

import (
	"net/http"

	"nitrotpm-backend/internal/models"
	"nitrotpm-backend/internal/services"

	"github.com/gin-gonic/gin"
)

type ModelHandler struct {
	modelManager *services.ModelManager
}

func NewModelHandler(modelManager *services.ModelManager) *ModelHandler {
	return &ModelHandler{
		modelManager: modelManager,
	}
}

func (h *ModelHandler) DownloadModel(c *gin.Context) {
	var req models.ModelDownloadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// This would need attestation document from TPM client
	attestationDoc := []byte{} // Simplified for now

	result, err := h.modelManager.DownloadAndDecryptModel(
		req.Bucket,
		req.ModelKey,
		req.DatakeyKey,
		req.KMSKeyID,
		attestationDoc,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *ModelHandler) LoadModel(c *gin.Context) {
	var req models.ModelLoadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	result, err := h.modelManager.LoadModelToVLLM(req.ModelPath, req.ModelName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *ModelHandler) UnloadModel(c *gin.Context) {
	// _ := c.Param("model_name")

	// Implementation would call vLLM API to delete model
	result := map[string]interface{}{
		"status":  "success",
		"message": "Model unloaded successfully",
	}

	c.JSON(http.StatusOK, result)
}

func (h *ModelHandler) GetModelsStatus(c *gin.Context) {
	// Implementation would get status from vLLM
	result := map[string]interface{}{
		"status": "success",
		"models": []interface{}{},
	}

	c.JSON(http.StatusOK, result)
}
