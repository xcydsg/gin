package handlers

import (
	"net/http"
	"strconv"
	"time"
	"unionmate/database"
	"unionmate/models"

	"github.com/gin-gonic/gin"
)

// TransactionResponse 交易响应
type TransactionResponse struct {
	ID           uint                `json:"id"`
	NFTID        uint                `json:"nft_id"`
	NFT          models.NFTResponse  `json:"nft"`
	BuyerID      uint                `json:"buyer_id"`
	Buyer        models.UserResponse `json:"buyer"`
	SellerID     uint                `json:"seller_id"`
	Seller       models.UserResponse `json:"seller"`
	Price        float64             `json:"price"`
	PriceUnit    string              `json:"price_unit"`
	HQCoinTxHash string              `json:"hqcoin_tx_hash"`
	NFTTxHash    string              `json:"nft_tx_hash"`
	Status       string              `json:"status"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

// GetUserTransactions 获取用户的交易记录
func GetUserTransactions(c *gin.Context) {
	// 获取用户ID
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权访问",
		})
		return
	}

	// 获取分页参数
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("page_size", "10")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	offset := (page - 1) * pageSize

	// 查询用户的交易记录（作为买家或卖家）
	var transactions []models.Transaction
	var total int64

	// 计算总数
	database.DB.Model(&models.Transaction{}).
		Where("buyer_id = ? OR seller_id = ?", userID, userID).
		Count(&total)

	// 查询交易记录
	if err := database.DB.
		Preload("NFT").
		Preload("Buyer").
		Preload("Seller").
		Where("buyer_id = ? OR seller_id = ?", userID, userID).
		Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&transactions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询交易记录失败",
			"error":   err.Error(),
		})
		return
	}

	// 转换为响应格式
	var responses []TransactionResponse
	for _, tx := range transactions {
		responses = append(responses, TransactionResponse{
			ID:           tx.ID,
			NFTID:        tx.NFTID,
			NFT:          tx.NFT.ToResponse(),
			BuyerID:      tx.BuyerID,
			Buyer:        tx.Buyer.ToResponse(),
			SellerID:     tx.SellerID,
			Seller:       tx.Seller.ToResponse(),
			Price:        tx.Price,
			PriceUnit:    tx.PriceUnit,
			HQCoinTxHash: tx.HQCoinTxHash,
			NFTTxHash:    tx.NFTTxHash,
			Status:       tx.Status,
			CreatedAt:    tx.CreatedAt,
			UpdatedAt:    tx.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data": gin.H{
			"transactions": responses,
			"pagination": gin.H{
				"page":        page,
				"page_size":   pageSize,
				"total":       total,
				"total_pages": (total + int64(pageSize) - 1) / int64(pageSize),
			},
		},
	})
}

// GetAllTransactions 获取所有交易记录（管理员）
func GetAllTransactions(c *gin.Context) {
	// 获取分页参数
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("page_size", "10")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	offset := (page - 1) * pageSize

	// 查询所有交易记录
	var transactions []models.Transaction
	var total int64

	// 计算总数
	database.DB.Model(&models.Transaction{}).Count(&total)

	// 查询交易记录
	if err := database.DB.
		Preload("NFT").
		Preload("Buyer").
		Preload("Seller").
		Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&transactions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询交易记录失败",
			"error":   err.Error(),
		})
		return
	}

	// 转换为响应格式
	var responses []TransactionResponse
	for _, tx := range transactions {
		responses = append(responses, TransactionResponse{
			ID:           tx.ID,
			NFTID:        tx.NFTID,
			NFT:          tx.NFT.ToResponse(),
			BuyerID:      tx.BuyerID,
			Buyer:        tx.Buyer.ToResponse(),
			SellerID:     tx.SellerID,
			Seller:       tx.Seller.ToResponse(),
			Price:        tx.Price,
			PriceUnit:    tx.PriceUnit,
			HQCoinTxHash: tx.HQCoinTxHash,
			NFTTxHash:    tx.NFTTxHash,
			Status:       tx.Status,
			CreatedAt:    tx.CreatedAt,
			UpdatedAt:    tx.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data": gin.H{
			"transactions": responses,
			"pagination": gin.H{
				"page":        page,
				"page_size":   pageSize,
				"total":       total,
				"total_pages": (total + int64(pageSize) - 1) / int64(pageSize),
			},
		},
	})
}

// GetTransactionStats 获取交易统计信息（管理员）
func GetTransactionStats(c *gin.Context) {
	var stats struct {
		TotalTransactions int64   `json:"total_transactions"`
		TotalVolume       float64 `json:"total_volume"`
		CompletedCount    int64   `json:"completed_count"`
		PendingCount      int64   `json:"pending_count"`
		FailedCount       int64   `json:"failed_count"`
	}

	// 总交易数
	database.DB.Model(&models.Transaction{}).Count(&stats.TotalTransactions)

	// 总交易量
	database.DB.Model(&models.Transaction{}).
		Where("status = ?", "completed").
		Select("COALESCE(SUM(price), 0)").
		Scan(&stats.TotalVolume)

	// 各状态交易数
	database.DB.Model(&models.Transaction{}).
		Where("status = ?", "completed").
		Count(&stats.CompletedCount)

	database.DB.Model(&models.Transaction{}).
		Where("status = ?", "pending").
		Count(&stats.PendingCount)

	database.DB.Model(&models.Transaction{}).
		Where("status = ?", "failed").
		Count(&stats.FailedCount)

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data":    stats,
	})
}
