package models

import (
	"time"

	"gorm.io/gorm"
)

// NFT NFT模型
type NFT struct {
	ID              uint           `json:"id" gorm:"primaryKey"`
	TokenID         uint64         `json:"token_id" gorm:"uniqueIndex;not null"`                                                        // 区块链上的Token ID
	ContractAddress string         `json:"contract_address" gorm:"not null;size:42"`                                                    // 合约地址
	OwnerID         *uint          `json:"owner_id" gorm:"index"`                                                                       // NFT所有者ID
	Owner           User           `json:"owner" gorm:"foreignKey:OwnerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"` // 关联用户
	WalletAddress   string         `json:"wallet_address" gorm:"not null;size:42;index"`                                                // NFT实际拥有的钱包地址
	IsForSale       bool           `json:"is_for_sale" gorm:"not null;default:false;index"`                                             // 是否出售
	Price           *float64       `json:"price" gorm:"type:decimal(18,8)"`                                                             // 出售价格
	PriceUnit       string         `json:"price_unit" gorm:"not null;default:'HQCoin';size:10;index"`                                   // 价格单位
	Name            string         `json:"name" gorm:"not null;size:255"`                                                               // NFT名称
	ImageURL        string         `json:"image_url" gorm:"not null;type:text"`                                                         // 图片URL
	MetadataURL     string         `json:"metadata_url" gorm:"type:text"`                                                               // 元数据URL
	Description     string         `json:"description" gorm:"type:text"`                                                                // 描述
	TxHash          string         `json:"tx_hash" gorm:"size:66"`                                                                      // 交易哈希
	BlockNumber     uint64         `json:"block_number"`                                                                                // 区块号
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"-" gorm:"index"`
}

// CreateNFTRequest 创建NFT请求
type CreateNFTRequest struct {
	WalletID    uint   `json:"wallet_id" binding:"required"`  // 钱包ID（用于获取私钥）
	ToAddress   string `json:"to_address" binding:"required"` // 接收地址
	Name        string `json:"name" binding:"required"`       // NFT名称
	ImageURL    string `json:"image_url" binding:"required"`  // 图片URL
	Description string `json:"description"`                   // 描述（可选）
}

// SellNFTRequest 出售NFT请求
type SellNFTRequest struct {
	Price     float64 `json:"price" binding:"required,min=0"` // 出售价格
	PriceUnit string  `json:"price_unit" binding:"required"`  // 价格单位
}

// BuyNFTRequest 购买NFT请求
type BuyNFTRequest struct {
	BuyerWalletID uint `json:"buyer_wallet_id" binding:"required"` // 购买者钱包ID
}

// Transaction 交易记录模型
type Transaction struct {
	ID           uint      `json:"id" gorm:"primaryKey"`
	NFTID        uint      `json:"nft_id" gorm:"not null;index"`
	NFT          NFT       `json:"nft" gorm:"foreignKey:NFTID;references:ID"`
	BuyerID      uint      `json:"buyer_id" gorm:"not null;index"`
	Buyer        User      `json:"buyer" gorm:"foreignKey:BuyerID;references:ID"`
	SellerID     uint      `json:"seller_id" gorm:"not null;index"`
	Seller       User      `json:"seller" gorm:"foreignKey:SellerID;references:ID"`
	Price        float64   `json:"price" gorm:"not null;type:decimal(18,8)"`
	PriceUnit    string    `json:"price_unit" gorm:"not null;size:10"`
	HQCoinTxHash string    `json:"hqcoin_tx_hash" gorm:"column:hq_coin_tx_hash;size:66"` // HQCoin转账交易哈希
	NFTTxHash    string    `json:"nft_tx_hash" gorm:"column:nft_tx_hash;size:66"`        // NFT转账交易哈希
	Status       string    `json:"status" gorm:"not null;default:'pending';size:20"`     // pending, completed, failed
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// NFTResponse NFT响应
type NFTResponse struct {
	ID              uint      `json:"id"`
	TokenID         uint64    `json:"token_id"`
	ContractAddress string    `json:"contract_address"`
	OwnerID         *uint     `json:"owner_id"`
	WalletAddress   string    `json:"wallet_address"`
	IsForSale       bool      `json:"is_for_sale"`
	Price           *float64  `json:"price"`
	PriceUnit       string    `json:"price_unit"`
	Name            string    `json:"name"`
	ImageURL        string    `json:"image_url"`
	MetadataURL     string    `json:"metadata_url"`
	Description     string    `json:"description"`
	TxHash          string    `json:"tx_hash"`
	BlockNumber     uint64    `json:"block_number"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// ToResponse 转换为响应格式
func (n *NFT) ToResponse() NFTResponse {
	return NFTResponse{
		ID:              n.ID,
		TokenID:         n.TokenID,
		ContractAddress: n.ContractAddress,
		OwnerID:         n.OwnerID,
		WalletAddress:   n.WalletAddress,
		IsForSale:       n.IsForSale,
		Price:           n.Price,
		PriceUnit:       n.PriceUnit,
		Name:            n.Name,
		ImageURL:        n.ImageURL,
		MetadataURL:     n.MetadataURL,
		Description:     n.Description,
		TxHash:          n.TxHash,
		BlockNumber:     n.BlockNumber,
		CreatedAt:       n.CreatedAt,
		UpdatedAt:       n.UpdatedAt,
	}
}
