package handlers

import (
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"unionmate/config"
	"unionmate/database"
	"unionmate/models"
	"unionmate/utils"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/gin-gonic/gin"
)

// 获取HQCoin合约地址
func getHQCoinContractAddress() string {
	contractConfig := config.GetContractConfig()
	return contractConfig.HQCoin
}

// HQCoin合约ABI（ERC-20标准）
const HQCOIN_CONTRACT_ABI = `[
	{
		"constant": true,
		"inputs": [
			{"name": "_owner", "type": "address"}
		],
		"name": "balanceOf",
		"outputs": [
			{"name": "balance", "type": "uint256"}
		],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "decimals",
		"outputs": [
			{"name": "", "type": "uint8"}
		],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "name",
		"outputs": [
			{"name": "", "type": "string"}
		],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "symbol",
		"outputs": [
			{"name": "", "type": "string"}
		],
		"type": "function"
	}
]`

// CreateWallet 创建钱包
func CreateWallet(c *gin.Context) {
	var req models.CreateWalletRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"error":   err.Error(),
		})
		return
	}

	// 检查用户是否存在
	var user models.User
	if err := database.DB.First(&user, req.OwnerID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "用户不存在",
		})
		return
	}

	// 生成钱包
	address, privateKey, publicKey, err := utils.GenerateWallet()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "生成钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 创建钱包记录
	wallet := models.Wallet{
		Address:    address,
		PrivateKey: privateKey,
		PublicKey:  publicKey,
		OwnerID:    &req.OwnerID,
		Balance:    "0",
	}

	if err := database.DB.Create(&wallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "保存钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 返回钱包信息（不包含私钥）
	response := models.WalletResponse{
		ID:        wallet.ID,
		Address:   wallet.Address,
		PublicKey: wallet.PublicKey,
		OwnerID:   wallet.OwnerID,
		Balance:   wallet.Balance,
		CreatedAt: wallet.CreatedAt,
		UpdatedAt: wallet.UpdatedAt,
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    201,
		"message": "钱包创建成功",
		"data":    response,
	})
}

// GetWallets 获取用户的所有钱包
func GetWallets(c *gin.Context) {
	userIDStr := c.Query("user_id")
	if userIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少user_id参数",
		})
		return
	}

	userID, err := strconv.ParseUint(userIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的user_id",
		})
		return
	}

	var wallets []models.Wallet
	if err := database.DB.Where("owner_id = ?", uint(userID)).Find(&wallets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 转换为响应格式，并查询实时余额
	var responses []models.WalletResponse
	for _, wallet := range wallets {
		// 尝试从区块链查询实时余额
		realTimeBalance := wallet.Balance // 默认使用数据库中的余额
		if blockchainBalance, err := utils.GetBalanceFromBlockchain(wallet.Address); err == nil {
			realTimeBalance = blockchainBalance
			// 更新数据库中的余额
			database.DB.Model(&wallet).Update("balance", blockchainBalance)
		}

		// 查询HQCoin余额
		hqcoinBalance := "0"
		if hqcoinBal, err := getHQCoinBalanceFromBlockchain(wallet.Address); err == nil {
			hqcoinBalance = hqcoinBal.String()
		}

		responses = append(responses, models.WalletResponse{
			ID:            wallet.ID,
			Address:       wallet.Address,
			PublicKey:     wallet.PublicKey,
			OwnerID:       wallet.OwnerID,
			Balance:       realTimeBalance,
			HQCoinBalance: hqcoinBalance,
			CreatedAt:     wallet.CreatedAt,
			UpdatedAt:     wallet.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data":    responses,
	})
}

// GetWallet 获取单个钱包信息
func GetWallet(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的钱包ID",
		})
		return
	}

	var wallet models.Wallet
	if err := database.DB.First(&wallet, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "钱包不存在",
		})
		return
	}

	// 尝试从区块链查询实时余额
	realTimeBalance := wallet.Balance // 默认使用数据库中的余额
	if blockchainBalance, err := utils.GetBalanceFromBlockchain(wallet.Address); err == nil {
		realTimeBalance = blockchainBalance
		// 更新数据库中的余额
		database.DB.Model(&wallet).Update("balance", blockchainBalance)
	}

	response := models.WalletResponse{
		ID:        wallet.ID,
		Address:   wallet.Address,
		PublicKey: wallet.PublicKey,
		OwnerID:   wallet.OwnerID,
		Balance:   realTimeBalance,
		CreatedAt: wallet.CreatedAt,
		UpdatedAt: wallet.UpdatedAt,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data":    response,
	})
}

// TransferHQCoin 转账HQCoin
func TransferHQCoin(c *gin.Context) {
	var req models.TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"error":   err.Error(),
		})
		return
	}

	// 验证目标地址格式
	if !utils.ValidateAddress(req.ToAddress) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的目标地址格式",
		})
		return
	}

	// 查找发送方钱包
	var fromWallet models.Wallet
	if err := database.DB.First(&fromWallet, req.FromWalletID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "发送方钱包不存在",
		})
		return
	}

	// 验证转账金额格式
	if _, err := utils.ParseEther(req.Amount); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的转账金额",
			"error":   err.Error(),
		})
		return
	}

	// 检查不能向自己转账
	if fromWallet.Address == req.ToAddress {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不能向自己转账",
		})
		return
	}

	// 执行HQCoin转账
	txHash, err := utils.TransferHQCoin(fromWallet.PrivateKey, req.ToAddress, req.Amount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "HQCoin转账失败",
			"error":   err.Error(),
		})
		return
	}

	// 更新发送方钱包的HQCoin余额
	// 这里简化处理，实际应该查询区块链获取最新余额
	// 或者通过事件监听来更新余额

	c.JSON(http.StatusOK, gin.H{
		"code":             200,
		"message":          "HQCoin转账成功",
		"transaction_hash": txHash,
		"from":             fromWallet.Address,
		"to":               req.ToAddress,
		"amount":           req.Amount,
	})
}

// TransferETH 转账ETH（模拟）
func TransferETH(c *gin.Context) {
	var req models.TransferETHRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"error":   err.Error(),
		})
		return
	}

	// 验证地址格式
	if !utils.ValidateAddress(req.FromAddress) || !utils.ValidateAddress(req.ToAddress) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的地址格式",
		})
		return
	}

	// 验证私钥格式
	if !utils.ValidatePrivateKey(req.PrivateKey) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的私钥格式",
		})
		return
	}

	// 验证私钥是否与发送地址匹配
	expectedAddress, err := utils.GetAddressFromPrivateKey(req.PrivateKey)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "私钥验证失败",
			"error":   err.Error(),
		})
		return
	}

	if expectedAddress != req.FromAddress {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "私钥与发送地址不匹配",
		})
		return
	}

	// 查找发送方钱包
	var fromWallet models.Wallet
	if err := database.DB.Where("address = ?", req.FromAddress).First(&fromWallet).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "发送方钱包不存在",
		})
		return
	}

	// 检查余额（这里简化处理，实际需要连接到以太坊网络查询真实余额）
	// 验证转账金额格式
	if _, err := utils.ParseEther(req.Amount); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的转账金额",
			"error":   err.Error(),
		})
		return
	}

	// 创建交易（模拟）
	tx, err := utils.CreateTransaction(req.FromAddress, req.ToAddress, req.Amount, req.PrivateKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "创建交易失败",
			"error":   err.Error(),
		})
		return
	}

	// 这里只是模拟，实际需要广播到以太坊网络
	// 在实际应用中，你需要连接到以太坊节点来发送交易

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "交易创建成功（模拟）",
		"data": gin.H{
			"transaction_hash": tx.Hash,
			"from":             req.FromAddress,
			"to":               req.ToAddress,
			"amount":           req.Amount,
			"gas_limit":        tx.GasLimit,
			"gas_price":        tx.GasPrice.String(),
		},
	})
}

// UpdateWalletBalance 更新钱包余额（模拟）
func UpdateWalletBalance(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的钱包ID",
		})
		return
	}

	var req struct {
		Balance string `json:"balance" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"error":   err.Error(),
		})
		return
	}

	// 验证余额格式
	if _, err := utils.ParseEther(req.Balance); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的余额格式",
			"error":   err.Error(),
		})
		return
	}

	var wallet models.Wallet
	if err := database.DB.First(&wallet, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "钱包不存在",
		})
		return
	}

	// 更新余额
	wallet.Balance = req.Balance
	if err := database.DB.Save(&wallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "更新余额失败",
			"error":   err.Error(),
		})
		return
	}

	response := models.WalletResponse{
		ID:        wallet.ID,
		Address:   wallet.Address,
		PublicKey: wallet.PublicKey,
		OwnerID:   wallet.OwnerID,
		Balance:   wallet.Balance,
		CreatedAt: wallet.CreatedAt,
		UpdatedAt: wallet.UpdatedAt,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "余额更新成功",
		"data":    response,
	})
}

// DeleteWallet 删除钱包
func DeleteWallet(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的钱包ID",
		})
		return
	}

	var wallet models.Wallet
	if err := database.DB.First(&wallet, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "钱包不存在",
		})
		return
	}

	if err := database.DB.Delete(&wallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "删除钱包失败",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "钱包删除成功",
	})
}

// ImportWalletFromMnemonic 从助记词导入钱包
func ImportWalletFromMnemonic(c *gin.Context) {
	var req models.ImportWalletRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"error":   err.Error(),
		})
		return
	}

	// 验证助记词
	if !utils.ValidateMnemonic(req.Mnemonic) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的助记词",
		})
		return
	}

	// 从助记词生成钱包
	address, privateKey, publicKey, err := utils.ImportWalletFromMnemonic(req.Mnemonic, req.AccountIndex)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "导入钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 获取用户ID
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权访问",
		})
		return
	}

	// 创建钱包记录
	wallet := models.Wallet{
		Address:    address,
		PrivateKey: privateKey,
		PublicKey:  publicKey,
		OwnerID:    func() *uint { id := userID.(uint); return &id }(),
		Balance:    "0",
	}

	if err := database.DB.Create(&wallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "保存钱包失败",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    201,
		"message": "钱包导入成功",
		"data":    wallet,
	})
}

// GenerateMnemonic 生成助记词
func GenerateMnemonic(c *gin.Context) {
	mnemonic, err := utils.GenerateMnemonic()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "生成助记词失败",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "生成助记词成功",
		"data": gin.H{
			"mnemonic": mnemonic,
		},
	})
}

// RefreshWalletBalance 刷新钱包余额
func RefreshWalletBalance(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的钱包ID",
		})
		return
	}

	var wallet models.Wallet
	if err := database.DB.First(&wallet, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "钱包不存在",
		})
		return
	}

	// 从区块链查询实时余额
	blockchainBalance, err := utils.GetBalanceFromBlockchain(wallet.Address)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询区块链余额失败",
			"error":   err.Error(),
		})
		return
	}

	// 更新数据库中的余额
	wallet.Balance = blockchainBalance
	if err := database.DB.Save(&wallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "更新余额失败",
			"error":   err.Error(),
		})
		return
	}

	response := models.WalletResponse{
		ID:        wallet.ID,
		Address:   wallet.Address,
		PublicKey: wallet.PublicKey,
		OwnerID:   wallet.OwnerID,
		Balance:   blockchainBalance,
		CreatedAt: wallet.CreatedAt,
		UpdatedAt: wallet.UpdatedAt,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "余额刷新成功",
		"data":    response,
	})
}

// GetNetworkConfig 获取网络配置
func GetNetworkConfig(c *gin.Context) {
	config := utils.GetNetworkConfig()
	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "获取网络配置成功",
		"data":    config,
	})
}

// GetHQCoinBalance 获取HQCoin代币余额
func GetHQCoinBalance(c *gin.Context) {
	walletIDStr := c.Param("id")
	walletID, err := strconv.ParseUint(walletIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的钱包ID",
		})
		return
	}

	// 获取用户ID
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权访问",
		})
		return
	}

	// 获取钱包信息
	var wallet models.Wallet
	if err := database.DB.Where("id = ? AND owner_id = ?", uint(walletID), userID.(uint)).First(&wallet).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "未找到指定的钱包或钱包不属于当前用户",
		})
		return
	}

	// 创建以太坊客户端连接
	client, err := ethclient.Dial(utils.DefaultNetwork.URL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "连接区块链网络失败",
			"error":   err.Error(),
		})
		return
	}
	defer client.Close()

	// 获取HQCoin余额
	balance, err := getHQCoinBalance(client, wallet.Address)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取HQCoin余额失败",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data": gin.H{
			"wallet_id":      wallet.ID,
			"address":        wallet.Address,
			"hqcoin_balance": balance.String(),
			"symbol":         "HQCoin",
		},
	})
}

// getHQCoinBalance 从区块链获取HQCoin余额
func getHQCoinBalance(client *ethclient.Client, address string) (*big.Int, error) {
	// 解析合约地址
	contractAddress := common.HexToAddress(getHQCoinContractAddress())
	accountAddress := common.HexToAddress(address)

	fmt.Printf("查询HQCoin余额 - 合约地址: %s, 账户地址: %s\n", contractAddress.Hex(), accountAddress.Hex())

	// 解析ABI
	parsedABI, err := abi.JSON(strings.NewReader(HQCOIN_CONTRACT_ABI))
	if err != nil {
		return nil, fmt.Errorf("解析ABI失败: %v", err)
	}

	// 创建合约实例
	contract := bind.NewBoundContract(contractAddress, parsedABI, client, client, client)

	// 调用balanceOf方法
	var result []interface{}
	err = contract.Call(&bind.CallOpts{}, &result, "balanceOf", accountAddress)
	if err != nil {
		return nil, fmt.Errorf("调用balanceOf失败: %v", err)
	}

	// 解析结果
	if len(result) == 0 {
		return nil, fmt.Errorf("balanceOf返回空结果")
	}

	balance, ok := result[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("无法解析余额结果")
	}

	fmt.Printf("HQCoin余额查询成功: %s\n", balance.String())
	return balance, nil
}

// getHQCoinBalanceFromBlockchain 从区块链获取HQCoin余额的辅助函数
func getHQCoinBalanceFromBlockchain(address string) (*big.Int, error) {
	// 连接到本地以太坊网络
	client, err := ethclient.Dial(utils.DefaultNetwork.URL)
	if err != nil {
		return nil, fmt.Errorf("连接以太坊网络失败: %v", err)
	}
	defer client.Close()

	// 获取HQCoin余额
	balance, err := getHQCoinBalance(client, address)
	if err != nil {
		return nil, fmt.Errorf("获取HQCoin余额失败: %v", err)
	}

	return balance, nil
}
