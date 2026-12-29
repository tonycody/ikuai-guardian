package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data":    data,
	})
}

func Err(c *gin.Context, httpStatus int, msg string) {
	c.JSON(httpStatus, gin.H{
		"code":    httpStatus,
		"message": msg,
	})
}
