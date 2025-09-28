package models

import (
	"time"

	"gorm.io/gorm"
)

// Wallet 钱包模型
type Wallet struct {
	ID         uint           `json:"id" gorm:"primaryKey"`
	Address    string         `json:"address" gorm:"uniqueIndex;not null;size:42"` // 以太坊地址
	PrivateKey string         `json:"-" gorm:"not null"`                           // 私钥，不返回给前端
	PublicKey  string         `json:"public_key" gorm:"not null"`
	OwnerID    *uint          `json:"owner_id" gorm:"index"`                                                                       // 钱包所有者ID
	Owner      User           `json:"owner" gorm:"foreignKey:OwnerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"` // 关联用户
	Balance    string         `json:"balance" gorm:"default:'0'"`                                                                  // ETH余额（字符串格式）
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `json:"-" gorm:"index"`
}

// CreateWalletRequest 创建钱包请求
type CreateWalletRequest struct {
	OwnerID uint `json:"owner_id" binding:"required"`
}

// ImportWalletRequest 导入钱包请求
type ImportWalletRequest struct {
	Mnemonic     string `json:"mnemonic" binding:"required"`
	AccountIndex int    `json:"account_index" binding:"min=0"`
}

// TransferRequest 转账请求
type TransferRequest struct {
	FromWalletID uint   `json:"from_wallet_id" binding:"required"`
	ToAddress    string `json:"to_address" binding:"required"`
	Amount       string `json:"amount" binding:"required"`
}

// TransferETHRequest ETH转账请求（保留旧接口兼容性）
type TransferETHRequest struct {
	FromAddress string `json:"from_address" binding:"required"`
	ToAddress   string `json:"to_address" binding:"required"`
	Amount      string `json:"amount" binding:"required"`
	PrivateKey  string `json:"private_key" binding:"required"`
}

// WalletResponse 钱包响应
type WalletResponse struct {
	ID            uint      `json:"id"`
	Address       string    `json:"address"`
	PublicKey     string    `json:"public_key"`
	OwnerID       *uint     `json:"owner_id"`
	Balance       string    `json:"balance"`
	HQCoinBalance string    `json:"hqcoin_balance"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
