package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Hello 简单的问候接口
func Hello(c *gin.Context) {
	name := c.DefaultQuery("name", "世界")
	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "你好, " + name + "!",
		"data": gin.H{
			"greeting": "欢迎使用Gin框架",
			"version":  "1.0.0",
		},
	})
}

// EchoRequest Echo请求结构体
type EchoRequest struct {
	Message string      `json:"message" binding:"required"`
	Data    interface{} `json:"data,omitempty"`
}

// EchoResponse Echo响应结构体
type EchoResponse struct {
	OriginalMessage string      `json:"original_message"`
	EchoMessage     string      `json:"echo_message"`
	Data            interface{} `json:"data,omitempty"`
	Timestamp       string      `json:"timestamp"`
}

// Echo 回显接口
func Echo(c *gin.Context) {
	var req EchoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"error":   err.Error(),
		})
		return
	}

	response := EchoResponse{
		OriginalMessage: req.Message,
		EchoMessage:     "回显: " + req.Message,
		Data:            req.Data,
		Timestamp:       "2024-01-01T00:00:00Z", // 实际项目中应该使用真实时间戳
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "回显成功",
		"data":    response,
	})
}
