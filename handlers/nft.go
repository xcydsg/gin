package handlers

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unionmate/database"
	"unionmate/models"
	"unionmate/utils"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// NFT合约地址
const NFT_CONTRACT_ADDRESS = "0x7B06bEEE851713cdb5ae57a707DE6C68c97cc2E5"

// NFT合约ABI（简化版本，只包含mint方法）
const NFT_CONTRACT_ABI = `[
	{
		"inputs": [
			{"internalType": "address", "name": "to", "type": "address"},
			{"internalType": "string", "name": "uri", "type": "string"}
		],
		"name": "mint",
		"outputs": [
			{"internalType": "uint256", "name": "", "type": "uint256"}
		],
		"stateMutability": "nonpayable",
		"type": "function"
	},
	{
		"inputs": [],
		"name": "tokenCounter",
		"outputs": [
			{"internalType": "uint256", "name": "", "type": "uint256"}
		],
		"stateMutability": "view",
		"type": "function"
	}
]`

// Pinata配置
const (
	PINATA_API_KEY    = "67dfba34c89b959c72e9"
	PINATA_API_SECRET = "4240ea3fb9be50984a1a1209ad012a54dcad8d9db1c61573e2df07f575c2a814"
	PINATA_JWT        = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySW5mb3JtYXRpb24iOnsiaWQiOiI2MjU3MWE5ZC02YzgyLTQxNzctOTUyMC1mZGQ4MzgyMDExZDYiLCJlbWFpbCI6IjE5MjU3Mzk2NjlAcXEuY29tIiwiZW1haWxfdmVyaWZpZWQiOnRydWUsInBpbl9wb2xpY3kiOnsicmVnaW9ucyI6W3siZGVzaXJlZFJlcGxpY2F0aW9uQ291bnQiOjEsImlkIjoiRlJBMSJ9LHsiZGVzaXJlZFJlcGxpY2F0aW9uQ291bnQiOjEsImlkIjoiTllDMSJ9XSwidmVyc2lvbiI6MX0sIm1mYV9lbmFibGVkIjpmYWxzZSwic3RhdHVzIjoiQUNUSVZFIn0sImF1dGhlbnRpY2F0aW9uVHlwZSI6InNjb3BlZEtleSIsInNjb3BlZEtleUtleSI6IjY3ZGZiYTM0Yzg5Yjk1OWM3MmU5Iiwic2NvcGVkS2V5U2VjcmV0IjoiNDI0MGVhM2ZiOWJlNTA5ODRhMWExMjA5YWQwMTJhNTRkY2FkOGQ5ZGIxYzYxNTczZTJkZjA3ZjU3NWMyYTgxNCIsImV4cCI6MTc5MDQwMzM2Nn0.W5ISdRCH2AXX5uN2hCVWFKcJ16Eo6X9I6jFdlY7K6j0"
	PINATA_BASE_URL   = "https://api.pinata.cloud"
)

// 元数据结构
type NFTMetadata struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Image       string      `json:"image"`
	Attributes  []Attribute `json:"attributes,omitempty"`
}

type Attribute struct {
	TraitType string `json:"trait_type"`
	Value     string `json:"value"`
}

// CreateNFT 铸造NFT
func CreateNFT(c *gin.Context) {
	var req models.CreateNFTRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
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

	// 验证接收地址格式
	if !utils.ValidateAddress(req.ToAddress) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的接收地址格式",
		})
		return
	}

	// 获取钱包信息
	var wallet models.Wallet
	if err := database.DB.Where("id = ? AND owner_id = ?", req.WalletID, userID.(uint)).First(&wallet).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "未找到指定的钱包或钱包不属于当前用户",
		})
		return
	}

	// 从私钥推导正确的地址
	privateKey, err := crypto.HexToECDSA(wallet.PrivateKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "私钥格式错误",
			"error":   err.Error(),
		})
		return
	}

	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "无法从私钥获取公钥",
		})
		return
	}
	fromAddress := crypto.PubkeyToAddress(*publicKeyECDSA).Hex()

	// 添加调试信息
	fmt.Printf("=== 地址推导调试 ===\n")
	fmt.Printf("数据库中的地址: %s\n", wallet.Address)
	fmt.Printf("从私钥推导的地址: %s\n", fromAddress)
	fmt.Printf("私钥: %s\n", wallet.PrivateKey)
	fmt.Printf("地址匹配: %t\n", fromAddress == wallet.Address)

	// 如果地址不匹配，更新数据库中的地址
	if fromAddress != wallet.Address {
		fmt.Printf("地址不匹配，更新数据库中的地址\n")
		wallet.Address = fromAddress
		if err := database.DB.Save(&wallet).Error; err != nil {
			fmt.Printf("更新钱包地址失败: %v\n", err)
		} else {
			fmt.Printf("钱包地址已更新为: %s\n", fromAddress)
		}
	}
	fmt.Printf("==================\n")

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

	// 获取合约实例（这里需要合约ABI，暂时使用简化版本）
	contractAddress := common.HexToAddress(NFT_CONTRACT_ADDRESS)

	// 创建元数据
	metadata := NFTMetadata{
		Name:        req.Name,
		Description: req.Description,
		Image:       req.ImageURL,
		Attributes: []Attribute{
			{TraitType: "Collection", Value: "HQNFT"},
			{TraitType: "Created", Value: time.Now().Format("2006-01-02")},
		},
	}

	// 生成元数据URL（这里简化处理，实际应该上传到IPFS或服务器）
	metadataURL := generateMetadataURL(metadata)

	// 使用钱包的私钥铸造NFT，传入数据库中的地址
	tokenID, txHash, blockNumber, err := mintNFT(client, contractAddress, req.ToAddress, req.ImageURL, metadataURL, wallet.PrivateKey, fromAddress)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "铸造NFT失败",
			"error":   err.Error(),
		})
		return
	}

	// 根据铸造目的地址查找对应的用户ID
	var targetWallet models.Wallet
	if err := database.DB.Where("address = ?", req.ToAddress).First(&targetWallet).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "未找到目标地址对应的钱包",
			"error":   "目标地址不存在于系统中",
		})
		return
	}

	// 检查目标钱包是否有有效的所有者ID
	if targetWallet.OwnerID == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "目标钱包没有关联的用户",
			"error":   "钱包所有者信息不完整",
		})
		return
	}

	// 添加调试信息
	fmt.Printf("=== NFT铸造调试信息 ===\n")
	fmt.Printf("目标地址: %s\n", req.ToAddress)
	fmt.Printf("目标钱包ID: %d\n", targetWallet.ID)
	fmt.Printf("目标钱包所有者ID: %v\n", targetWallet.OwnerID)
	if targetWallet.OwnerID != nil {
		fmt.Printf("所有者ID值: %d\n", *targetWallet.OwnerID)
	}
	fmt.Printf("====================\n")

	// 保存NFT到数据库
	nft := models.NFT{
		TokenID:         tokenID,
		ContractAddress: NFT_CONTRACT_ADDRESS,
		OwnerID:         targetWallet.OwnerID, // 使用目标钱包的所有者ID
		WalletAddress:   req.ToAddress,        // 保存实际的钱包地址
		IsForSale:       false,                // 默认不出售
		Price:           nil,                  // 默认无价格
		PriceUnit:       "HQCoin",             // 默认使用HQCoin
		Name:            req.Name,
		ImageURL:        req.ImageURL,
		MetadataURL:     metadataURL,
		Description:     req.Description,
		TxHash:          txHash,
		BlockNumber:     blockNumber,
	}

	if err := database.DB.Create(&nft).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "保存NFT失败",
			"error":   err.Error(),
		})
		return
	}

	// 返回响应
	response := models.NFTResponse{
		ID:              nft.ID,
		TokenID:         nft.TokenID,
		ContractAddress: nft.ContractAddress,
		OwnerID:         nft.OwnerID,
		WalletAddress:   nft.WalletAddress,
		IsForSale:       nft.IsForSale,
		Price:           nft.Price,
		PriceUnit:       nft.PriceUnit,
		Name:            nft.Name,
		ImageURL:        nft.ImageURL,
		MetadataURL:     nft.MetadataURL,
		Description:     nft.Description,
		TxHash:          nft.TxHash,
		BlockNumber:     nft.BlockNumber,
		CreatedAt:       nft.CreatedAt,
		UpdatedAt:       nft.UpdatedAt,
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    201,
		"message": "NFT铸造成功",
		"data":    response,
	})
}

// GetNFTs 获取用户的NFT列表
func GetNFTs(c *gin.Context) {
	userIDStr := c.Query("user_id")
	walletAddress := c.Query("wallet_address")

	// 获取分页参数
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("page_size", "8")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 100 {
		pageSize = 8
	}

	offset := (page - 1) * pageSize

	var nfts []models.NFT
	var total int64
	var queryErr error

	if walletAddress != "" {
		// 直接通过钱包地址查询NFT
		// 计算总数
		database.DB.Model(&models.NFT{}).Where("wallet_address = ?", walletAddress).Count(&total)
		// 查询NFT记录
		queryErr = database.DB.Where("wallet_address = ?", walletAddress).
			Order("created_at DESC").
			Offset(offset).
			Limit(pageSize).
			Find(&nfts).Error
	} else if userIDStr != "" {
		// 通过用户ID查询NFT
		userID, parseErr := strconv.ParseUint(userIDStr, 10, 32)
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "无效的user_id",
			})
			return
		}
		// 计算总数
		database.DB.Model(&models.NFT{}).Where("owner_id = ?", uint(userID)).Count(&total)
		// 查询NFT记录
		queryErr = database.DB.Where("owner_id = ?", uint(userID)).
			Order("created_at DESC").
			Offset(offset).
			Limit(pageSize).
			Find(&nfts).Error
	} else {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少user_id或wallet_address参数",
		})
		return
	}

	if queryErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询NFT失败",
			"error":   queryErr.Error(),
		})
		return
	}

	// 转换为响应格式
	var responses []models.NFTResponse
	for _, nft := range nfts {
		responses = append(responses, models.NFTResponse{
			ID:              nft.ID,
			TokenID:         nft.TokenID,
			ContractAddress: nft.ContractAddress,
			OwnerID:         nft.OwnerID,
			WalletAddress:   nft.WalletAddress,
			IsForSale:       nft.IsForSale,
			Price:           nft.Price,
			PriceUnit:       nft.PriceUnit,
			Name:            nft.Name,
			ImageURL:        nft.ImageURL,
			MetadataURL:     nft.MetadataURL,
			Description:     nft.Description,
			TxHash:          nft.TxHash,
			BlockNumber:     nft.BlockNumber,
			CreatedAt:       nft.CreatedAt,
			UpdatedAt:       nft.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":      200,
		"message":   "查询成功",
		"data":      responses,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetNFT 获取单个NFT信息
func GetNFT(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的NFT ID",
		})
		return
	}

	var nft models.NFT
	if err := database.DB.First(&nft, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "NFT不存在",
		})
		return
	}

	response := models.NFTResponse{
		ID:              nft.ID,
		TokenID:         nft.TokenID,
		ContractAddress: nft.ContractAddress,
		OwnerID:         nft.OwnerID,
		Name:            nft.Name,
		ImageURL:        nft.ImageURL,
		MetadataURL:     nft.MetadataURL,
		Description:     nft.Description,
		TxHash:          nft.TxHash,
		BlockNumber:     nft.BlockNumber,
		CreatedAt:       nft.CreatedAt,
		UpdatedAt:       nft.UpdatedAt,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data":    response,
	})
}

// UploadImage 上传图片到Pinata IPFS
func UploadImage(c *gin.Context) {
	fmt.Printf("=== 图片上传调试 ===\n")

	// 获取上传的文件
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		fmt.Printf("获取上传文件失败: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "获取上传文件失败",
			"error":   err.Error(),
		})
		return
	}
	defer file.Close()

	fmt.Printf("文件名: %s\n", header.Filename)
	fmt.Printf("文件大小: %d bytes\n", header.Size)

	// 验证文件类型
	contentType := header.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "只支持图片文件",
		})
		return
	}

	// 上传到Pinata IPFS
	fmt.Printf("开始上传到Pinata IPFS...\n")
	ipfsHash, err := uploadToPinata(file, header.Filename)
	if err != nil {
		fmt.Printf("上传到Pinata失败: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "上传到IPFS失败",
			"error":   err.Error(),
		})
		return
	}

	fmt.Printf("上传成功，IPFS Hash: %s\n", ipfsHash)

	// 生成IPFS URL
	imageURL := fmt.Sprintf("https://gateway.pinata.cloud/ipfs/%s", ipfsHash)

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "图片上传成功",
		"data": gin.H{
			"image_url": imageURL,
			"ipfs_hash": ipfsHash,
			"filename":  header.Filename,
		},
	})
}

// 辅助函数

// uploadToPinata 上传文件到Pinata IPFS
func uploadToPinata(file io.Reader, filename string) (string, error) {
	// 创建multipart form data
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	// 添加文件字段
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}

	if _, err = io.Copy(fw, file); err != nil {
		return "", err
	}

	// 添加元数据
	metadata := map[string]string{
		"name": filename,
	}

	metadataJSON, _ := json.Marshal(metadata)
	w.WriteField("pinataMetadata", string(metadataJSON))

	// 添加选项
	options := map[string]interface{}{
		"cidVersion": 1,
	}

	optionsJSON, _ := json.Marshal(options)
	w.WriteField("pinataOptions", string(optionsJSON))

	w.Close()

	// 创建HTTP请求
	req, err := http.NewRequest("POST", PINATA_BASE_URL+"/pinning/pinFileToIPFS", &b)
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("pinata_api_key", PINATA_API_KEY)
	req.Header.Set("pinata_secret_api_key", PINATA_API_SECRET)

	// 发送请求
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// 解析响应
	var result struct {
		IpfsHash string `json:"IpfsHash"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	return result.IpfsHash, nil
}

// uploadMetadataToPinata 上传元数据到Pinata IPFS
func uploadMetadataToPinata(metadata NFTMetadata) (string, error) {
	// 将元数据转换为JSON
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}

	// 创建multipart form data
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	// 添加JSON数据
	fw, err := w.CreateFormFile("file", "metadata.json")
	if err != nil {
		return "", err
	}

	if _, err = fw.Write(metadataJSON); err != nil {
		return "", err
	}

	// 添加元数据
	pinataMetadata := map[string]string{
		"name": metadata.Name + " - Metadata",
	}

	metadataBytes, _ := json.Marshal(pinataMetadata)
	w.WriteField("pinataMetadata", string(metadataBytes))

	// 添加选项
	options := map[string]interface{}{
		"cidVersion": 1,
	}

	optionsJSON, _ := json.Marshal(options)
	w.WriteField("pinataOptions", string(optionsJSON))

	w.Close()

	// 创建HTTP请求
	req, err := http.NewRequest("POST", PINATA_BASE_URL+"/pinning/pinFileToIPFS", &b)
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("pinata_api_key", PINATA_API_KEY)
	req.Header.Set("pinata_secret_api_key", PINATA_API_SECRET)

	// 发送请求
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// 解析响应
	var result struct {
		IpfsHash string `json:"IpfsHash"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	return result.IpfsHash, nil
}

// generateMetadataURL 生成元数据URL
func generateMetadataURL(metadata NFTMetadata) string {
	// 上传元数据到Pinata IPFS
	ipfsHash, err := uploadMetadataToPinata(metadata)
	if err != nil {
		// 如果上传失败，返回模拟URL
		return fmt.Sprintf("https://api.example.com/metadata/%s", uuid.New().String())
	}

	return fmt.Sprintf("https://gateway.pinata.cloud/ipfs/%s", ipfsHash)
}

// mintNFT 铸造NFT（使用私钥签名）
func mintNFT(client *ethclient.Client, contractAddress common.Address, toAddress, imageURL, metadataURL, privateKeyHex, fromAddress string) (uint64, string, uint64, error) {
	// 添加调试信息
	fmt.Printf("=== 钱包调试信息 ===\n")
	fmt.Printf("使用数据库中的地址: %s\n", fromAddress)
	fmt.Printf("原始私钥: %s\n", privateKeyHex)
	fmt.Printf("私钥长度: %d\n", len(privateKeyHex))

	// 解析私钥
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return 0, "", 0, fmt.Errorf("无效的私钥: %v", err)
	}

	// 验证私钥与地址是否匹配（可选）
	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return 0, "", 0, fmt.Errorf("无法从私钥获取公钥")
	}
	derivedAddress := crypto.PubkeyToAddress(*publicKeyECDSA)

	fmt.Printf("从私钥推导的地址: %s\n", derivedAddress.Hex())
	fmt.Printf("数据库中的地址: %s\n", fromAddress)
	fmt.Printf("地址匹配: %t\n", derivedAddress.Hex() == fromAddress)
	fmt.Printf("==================\n")

	// 获取链ID
	chainID, err := client.NetworkID(context.Background())
	if err != nil {
		return 0, "", 0, fmt.Errorf("获取链ID失败: %v", err)
	}

	// 如果获取的链ID不正确，使用正确的链ID
	if chainID.Uint64() != 887766 {
		fmt.Printf("警告: 获取的链ID %d 与预期不符，使用正确的链ID 887766\n", chainID.Uint64())
		chainID = big.NewInt(887766)
	}

	// 创建认证器
	auth, err := bind.NewKeyedTransactorWithChainID(privateKey, chainID)
	if err != nil {
		return 0, "", 0, fmt.Errorf("创建认证器失败: %v", err)
	}

	// 设置gas价格
	gasPrice, err := client.SuggestGasPrice(context.Background())
	if err != nil {
		return 0, "", 0, fmt.Errorf("获取gas价格失败: %v", err)
	}
	auth.GasPrice = gasPrice

	// 设置gas限制
	auth.GasLimit = 300000 // 预估gas限制

	// 检查钱包余额（使用数据库中的地址）
	fromAddr := common.HexToAddress(fromAddress)
	balance, err := client.BalanceAt(context.Background(), fromAddr, nil)
	if err != nil {
		return 0, "", 0, fmt.Errorf("获取钱包余额失败: %v", err)
	}

	// 计算预估的gas费用 (gasPrice * gasLimit)
	estimatedGasCost := new(big.Int).Mul(auth.GasPrice, big.NewInt(int64(auth.GasLimit)))

	// 添加详细的调试信息
	fmt.Printf("=== 钱包余额调试信息 ===\n")
	fmt.Printf("使用数据库中的地址: %s\n", fromAddress)
	fmt.Printf("区块链查询的余额: %s wei\n", balance.String())
	fmt.Printf("预估gas费用: %s wei\n", estimatedGasCost.String())
	fmt.Printf("Gas价格: %s wei\n", auth.GasPrice.String())
	fmt.Printf("Gas限制: %d\n", auth.GasLimit)
	fmt.Printf("========================\n")

	// 检查余额是否足够支付gas费用
	if balance.Cmp(estimatedGasCost) < 0 {
		return 0, "", 0, fmt.Errorf("钱包余额不足，需要至少 %s wei 来支付gas费用，当前余额: %s wei", estimatedGasCost.String(), balance.String())
	}

	// 解析ABI
	parsedABI, err := abi.JSON(strings.NewReader(NFT_CONTRACT_ABI))
	if err != nil {
		return 0, "", 0, fmt.Errorf("解析ABI失败: %v", err)
	}

	// 创建合约实例
	contract := bind.NewBoundContract(contractAddress, parsedABI, client, client, client)

	// 调用mint方法
	toAddr := common.HexToAddress(toAddress)

	// 添加调试信息
	fmt.Printf("=== 交易调试信息 ===\n")
	fmt.Printf("  发送地址: %s\n", fromAddress)
	fmt.Printf("  接收地址: %s\n", toAddr.Hex())
	fmt.Printf("  合约地址: %s\n", contractAddress.Hex())
	fmt.Printf("  钱包余额: %s wei\n", balance.String())
	fmt.Printf("  Gas价格: %s wei\n", auth.GasPrice.String())
	fmt.Printf("  Gas限制: %d\n", auth.GasLimit)
	fmt.Printf("  元数据URL: %s\n", metadataURL)
	fmt.Printf("  链ID: %s\n", chainID.String())
	fmt.Printf("==================\n")

	// 验证发送地址格式
	if !common.IsHexAddress(fromAddress) {
		return 0, "", 0, fmt.Errorf("无效的发送地址格式: %s", fromAddress)
	}

	// 验证接收地址格式
	if !common.IsHexAddress(toAddress) {
		return 0, "", 0, fmt.Errorf("无效的接收地址格式: %s", toAddress)
	}

	tx, err := contract.Transact(auth, "mint", toAddr, metadataURL)
	if err != nil {
		fmt.Printf("交易失败详情: %v\n", err)
		return 0, "", 0, fmt.Errorf("调用mint方法失败: %v", err)
	}

	// 等待交易确认
	receipt, err := bind.WaitMined(context.Background(), client, tx)
	if err != nil {
		return 0, "", 0, fmt.Errorf("等待交易确认失败: %v", err)
	}

	// 从交易日志中获取Token ID
	var tokenID uint64 = 1 // 默认从1开始

	// 尝试从交易日志中解析Token ID
	if len(receipt.Logs) > 0 {
		// 查找Transfer事件来获取Token ID
		// 对于ERC-721，Transfer事件的第一个topic是事件签名，第二个是from，第三个是to，第四个是tokenId
		for _, log := range receipt.Logs {
			// Transfer事件签名: keccak256("Transfer(address,address,uint256)")
			transferEventSig := crypto.Keccak256Hash([]byte("Transfer(address,address,uint256)"))
			if len(log.Topics) >= 4 && log.Topics[0] == transferEventSig {
				// 第四个topic是tokenId
				tokenID = new(big.Int).SetBytes(log.Topics[3].Bytes()).Uint64()
				fmt.Printf("从Transfer事件解析到Token ID: %d\n", tokenID)
				break
			}
		}
	}

	// 如果没有找到Transfer事件，使用递增的Token ID
	if tokenID == 1 && len(receipt.Logs) == 0 {
		// 这里可以查询合约的tokenCounter来获取下一个Token ID
		// 暂时使用1作为默认值
		fmt.Printf("未找到Transfer事件，使用默认Token ID: %d\n", tokenID)
	}

	return tokenID, tx.Hash().Hex(), receipt.BlockNumber.Uint64(), nil
}

// GetUserWallets 获取用户的钱包列表（用于铸造NFT时选择钱包）
func GetUserWallets(c *gin.Context) {
	// 获取用户ID
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权访问",
		})
		return
	}

	// 获取用户的所有钱包
	var wallets []models.Wallet
	if err := database.DB.Where("owner_id = ?", userID.(uint)).Find(&wallets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 返回钱包列表（不包含私钥）
	var walletList []gin.H
	for _, wallet := range wallets {
		// 查询HQCoin余额
		hqcoinBalance := "0"
		if hqcoinBal, err := getHQCoinBalanceFromBlockchain(wallet.Address); err == nil {
			hqcoinBalance = hqcoinBal.String()
		}

		walletList = append(walletList, gin.H{
			"id":             wallet.ID,
			"address":        wallet.Address,
			"balance":        wallet.Balance,
			"hqcoin_balance": hqcoinBalance,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data":    walletList,
	})
}

// GetMarketplaceNFTs 获取市场中的NFT（出售中的NFT）
func GetMarketplaceNFTs(c *gin.Context) {
	// 获取分页参数
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("page_size", "8")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 100 {
		pageSize = 8
	}

	offset := (page - 1) * pageSize

	var nfts []models.NFT
	var total int64

	// 计算总数
	database.DB.Model(&models.NFT{}).Where("is_for_sale = ?", true).Count(&total)

	// 查询NFT记录
	if err := database.DB.Where("is_for_sale = ?", true).
		Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&nfts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询市场NFT失败",
			"error":   err.Error(),
		})
		return
	}

	// 转换为响应格式
	var responses []models.NFTResponse
	for _, nft := range nfts {
		responses = append(responses, models.NFTResponse{
			ID:              nft.ID,
			TokenID:         nft.TokenID,
			ContractAddress: nft.ContractAddress,
			OwnerID:         nft.OwnerID,
			WalletAddress:   nft.WalletAddress,
			IsForSale:       nft.IsForSale,
			Price:           nft.Price,
			PriceUnit:       nft.PriceUnit,
			Name:            nft.Name,
			ImageURL:        nft.ImageURL,
			MetadataURL:     nft.MetadataURL,
			Description:     nft.Description,
			TxHash:          nft.TxHash,
			BlockNumber:     nft.BlockNumber,
			CreatedAt:       nft.CreatedAt,
			UpdatedAt:       nft.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":      200,
		"message":   "查询成功",
		"data":      responses,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// SellNFT 出售NFT
func SellNFT(c *gin.Context) {
	nftIDStr := c.Param("id")
	nftID, err := strconv.ParseUint(nftIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的NFT ID",
		})
		return
	}

	var req models.SellNFTRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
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

	// 查找NFT
	var nft models.NFT
	if err := database.DB.First(&nft, uint(nftID)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "NFT不存在",
		})
		return
	}

	// 检查NFT是否属于当前用户
	if nft.OwnerID == nil || *nft.OwnerID != userID.(uint) {
		c.JSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": "您没有权限出售此NFT",
		})
		return
	}

	// 获取NFT所有者的钱包信息
	var ownerWallet models.Wallet
	if err := database.DB.Where("address = ?", nft.WalletAddress).First(&ownerWallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取NFT所有者钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 授权NFT给市场合约
	approvalTxHash, err := utils.ApproveNFT(ownerWallet.PrivateKey, fmt.Sprintf("%d", nft.TokenID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "NFT授权失败",
			"error":   err.Error(),
		})
		return
	}

	// 更新NFT为出售状态
	if err := database.DB.Model(&nft).Updates(map[string]interface{}{
		"is_for_sale": true,
		"price":       req.Price,
		"price_unit":  req.PriceUnit,
		"tx_hash":     approvalTxHash, // 记录授权交易哈希
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "更新NFT失败",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":             200,
		"message":          "NFT已上架出售",
		"approval_tx_hash": approvalTxHash,
	})
}

// CancelSale 取消出售NFT
func CancelSale(c *gin.Context) {
	nftIDStr := c.Param("id")
	nftID, err := strconv.ParseUint(nftIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的NFT ID",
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

	// 查找NFT
	var nft models.NFT
	if err := database.DB.First(&nft, uint(nftID)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "NFT不存在",
		})
		return
	}

	// 检查NFT是否属于当前用户
	if nft.OwnerID == nil || *nft.OwnerID != userID.(uint) {
		c.JSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": "您没有权限操作此NFT",
		})
		return
	}

	// 获取NFT所有者的钱包信息
	var ownerWallet models.Wallet
	if err := database.DB.Where("address = ?", nft.WalletAddress).First(&ownerWallet).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取NFT所有者钱包失败",
			"error":   err.Error(),
		})
		return
	}

	// 取消NFT授权
	revokeTxHash, err := utils.RevokeNFTApproval(ownerWallet.PrivateKey, fmt.Sprintf("%d", nft.TokenID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "取消NFT授权失败",
			"error":   err.Error(),
		})
		return
	}

	// 更新NFT为不出售状态
	if err := database.DB.Model(&nft).Updates(map[string]interface{}{
		"is_for_sale": false,
		"price":       nil,
		"price_unit":  "HQCoin",     // 重置为默认单位
		"tx_hash":     revokeTxHash, // 记录取消授权交易哈希
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "更新NFT失败",
			"error":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":           200,
		"message":        "NFT已下架",
		"revoke_tx_hash": revokeTxHash,
	})
}

// BuyNFT 购买NFT
func BuyNFT(c *gin.Context) {
	// 添加panic恢复
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("BuyNFT发生panic: %v\n", r)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "服务器内部错误",
				"error":   fmt.Sprintf("%v", r),
			})
		}
	}()

	fmt.Printf("=== 开始购买NFT ===\n")
	nftIDStr := c.Param("id")
	fmt.Printf("NFT ID参数: %s\n", nftIDStr)

	nftID, err := strconv.ParseUint(nftIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的NFT ID",
		})
		return
	}

	var req models.BuyNFTRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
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

	// 查找NFT
	var nft models.NFT
	if err := database.DB.Preload("Owner").First(&nft, uint(nftID)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "NFT不存在",
		})
		return
	}

	// 添加NFT信息调试
	fmt.Printf("=== NFT信息调试 ===\n")
	fmt.Printf("NFT ID: %d\n", nft.ID)
	fmt.Printf("NFT TokenID: %d\n", nft.TokenID)
	fmt.Printf("NFT WalletAddress: %s\n", nft.WalletAddress)
	fmt.Printf("NFT OwnerID: %v\n", nft.OwnerID)
	if nft.OwnerID != nil {
		fmt.Printf("NFT OwnerID值: %d\n", *nft.OwnerID)
	}
	if nft.Owner.ID != 0 {
		fmt.Printf("NFT Owner用户名: %s\n", nft.Owner.Username)
	}
	fmt.Printf("==================\n")

	// 检查NFT是否在出售
	if !nft.IsForSale {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "此NFT不在出售中",
		})
		return
	}

	// 获取购买者钱包
	var buyerWallet models.Wallet
	if err := database.DB.First(&buyerWallet, req.BuyerWalletID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "购买者钱包不存在",
		})
		return
	}

	// 检查钱包是否属于当前用户
	if buyerWallet.OwnerID == nil || *buyerWallet.OwnerID != userID.(uint) {
		c.JSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": "您没有权限使用此钱包",
		})
		return
	}

	// 检查不能从同一个钱包购买到同一个钱包（防止无意义的交易）
	if nft.WalletAddress == buyerWallet.Address {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不能从同一个钱包购买到同一个钱包",
		})
		return
	}

	// 先执行区块链交易，再更新数据库
	// 这样可以避免长时间持有数据库锁

	// 获取卖家的钱包信息
	var sellerWallet models.Wallet
	fmt.Printf("=== 查找卖家钱包调试信息 ===\n")
	fmt.Printf("NFT ID: %d\n", nft.ID)
	fmt.Printf("NFT WalletAddress: %s\n", nft.WalletAddress)
	if nft.OwnerID != nil {
		fmt.Printf("NFT OwnerID: %d\n", *nft.OwnerID)
	} else {
		fmt.Printf("NFT OwnerID: nil\n")
	}
	fmt.Printf("========================\n")

	if err := database.DB.Where("address = ?", nft.WalletAddress).First(&sellerWallet).Error; err != nil {
		fmt.Printf("查找卖家钱包失败: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取卖家钱包失败",
			"error":   err.Error(),
		})
		return
	}

	if sellerWallet.OwnerID != nil {
		fmt.Printf("找到卖家钱包: %s, 所有者ID: %d\n", sellerWallet.Address, *sellerWallet.OwnerID)
	} else {
		fmt.Printf("找到卖家钱包: %s, 所有者ID: nil\n", sellerWallet.Address)
	}

	// 计算HQCoin转账金额（假设价格单位是HQCoin）
	var transferAmount *big.Int
	if nft.PriceUnit == "HQCoin" {
		// 检查价格是否存在
		if nft.Price == nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "NFT价格未设置",
			})
			return
		}

		// 将价格转换为Wei单位（HQCoin有18位小数）
		priceFloat := *nft.Price
		fmt.Printf("NFT价格: %f\n", priceFloat)

		// 使用更精确的方法计算Wei
		priceStr := fmt.Sprintf("%.18f", priceFloat)
		priceBigFloat, ok := new(big.Float).SetString(priceStr)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "价格格式错误",
			})
			return
		}

		// 乘以10^18转换为Wei
		multiplier := new(big.Float).SetInt64(1000000000000000000) // 10^18
		priceWei := new(big.Float).Mul(priceBigFloat, multiplier)

		// 转换为big.Int
		transferAmount, _ = priceWei.Int(nil)
		fmt.Printf("转换后的Wei金额: %s\n", transferAmount.String())
	} else {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "只支持HQCoin购买",
		})
		return
	}

	// 检查transferAmount是否有效
	if transferAmount == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "转账金额计算失败",
		})
		return
	}

	// 执行链上交易
	fmt.Printf("=== 开始执行链上交易 ===\n")
	fmt.Printf("买家钱包地址: %s\n", buyerWallet.Address)
	fmt.Printf("卖家钱包地址: %s\n", sellerWallet.Address)
	fmt.Printf("转账金额: %s\n", transferAmount.String())
	fmt.Printf("NFT TokenID: %d\n", nft.TokenID)
	fmt.Printf("====================\n")

	// 1. 买家向卖家转账HQCoin
	fmt.Printf("开始HQCoin转账...\n")
	// 将Wei转换为Ether字符串格式
	transferAmountFloat := new(big.Float).SetInt(transferAmount)
	divisor := new(big.Float).SetInt64(1000000000000000000) // 10^18
	transferAmountEther := new(big.Float).Quo(transferAmountFloat, divisor)
	transferAmountStr := transferAmountEther.Text('f', 18)

	hqcoinTxHash, err := utils.TransferHQCoin(buyerWallet.PrivateKey, sellerWallet.Address, transferAmountStr)
	if err != nil {
		fmt.Printf("HQCoin转账失败: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "HQCoin转账失败",
			"error":   err.Error(),
		})
		return
	}
	fmt.Printf("HQCoin转账成功，交易哈希: %s\n", hqcoinTxHash)

	// 2. 卖家向买家转账NFT
	nftTxHash, err := utils.TransferNFT(sellerWallet.PrivateKey, buyerWallet.Address, fmt.Sprintf("%d", nft.TokenID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "NFT转账失败",
			"error":   err.Error(),
		})
		return
	}

	// 3. 保存原始信息用于交易记录（在更新NFT之前）
	var originalPrice float64
	if nft.Price != nil {
		originalPrice = *nft.Price
	} else {
		originalPrice = 0.0 // 如果价格为nil，使用0
	}
	originalPriceUnit := nft.PriceUnit

	// 保存原始卖家ID（在更新NFT所有权之前）
	var originalSellerID uint

	// 优先使用卖家钱包的OwnerID，因为这是最可靠的卖家信息
	if sellerWallet.OwnerID != nil {
		originalSellerID = *sellerWallet.OwnerID
		fmt.Printf("使用卖家钱包的OwnerID作为卖家ID: %d\n", originalSellerID)
	} else if nft.OwnerID != nil {
		// 如果卖家钱包没有OwnerID，尝试使用NFT的OwnerID
		originalSellerID = *nft.OwnerID
		fmt.Printf("使用NFT的OwnerID作为卖家ID: %d\n", originalSellerID)
	} else {
		fmt.Printf("无法确定卖家ID - NFT.OwnerID: %v, sellerWallet.OwnerID: %v\n", nft.OwnerID, sellerWallet.OwnerID)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "无法确定卖家ID",
		})
		return
	}

	// 4. 更新数据库中的NFT所有权（使用新的事务）
	dbTx := database.DB.Begin()
	if dbTx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "开始数据库事务失败",
			"error":   dbTx.Error.Error(),
		})
		return
	}

	// 添加更新前的调试信息
	fmt.Printf("=== 更新NFT所有权 ===\n")
	fmt.Printf("NFT ID: %d\n", nft.ID)
	fmt.Printf("更新前OwnerID: %v\n", nft.OwnerID)
	fmt.Printf("新OwnerID (买家ID): %d\n", userID.(uint))
	fmt.Printf("新钱包地址: %s\n", buyerWallet.Address)
	fmt.Printf("==================\n")

	// 执行更新操作
	updateData := map[string]interface{}{
		"owner_id":       userID.(uint),
		"wallet_address": buyerWallet.Address,
		"is_for_sale":    false,
		"price":          nil,
		"price_unit":     "HQCoin",  // 重置为默认单位
		"tx_hash":        nftTxHash, // 更新NFT转账交易哈希
	}

	fmt.Printf("准备更新NFT，更新数据: %+v\n", updateData)

	// 尝试使用Select方法明确指定要更新的字段
	result := dbTx.Model(&nft).Select("owner_id", "wallet_address", "is_for_sale", "price", "price_unit", "tx_hash").Updates(updateData)
	if result.Error != nil {
		dbTx.Rollback()
		fmt.Printf("更新NFT所有权失败: %v\n", result.Error)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "更新NFT所有权失败",
			"error":   result.Error.Error(),
		})
		return
	}

	fmt.Printf("NFT更新SQL执行结果: 影响行数=%d, 错误=%v\n", result.RowsAffected, result.Error)

	// 验证更新是否成功
	var updatedNFT models.NFT
	if err := dbTx.First(&updatedNFT, nft.ID).Error; err != nil {
		fmt.Printf("查询更新后的NFT失败: %v\n", err)
	} else {
		fmt.Printf("=== 更新后NFT信息 ===\n")
		fmt.Printf("NFT ID: %d\n", updatedNFT.ID)
		fmt.Printf("更新后OwnerID: %v\n", updatedNFT.OwnerID)
		if updatedNFT.OwnerID != nil {
			fmt.Printf("更新后OwnerID值: %d\n", *updatedNFT.OwnerID)
		}
		fmt.Printf("更新后钱包地址: %s\n", updatedNFT.WalletAddress)
		fmt.Printf("====================\n")
	}

	// 5. 创建交易记录
	fmt.Printf("=== 创建交易记录 ===\n")
	fmt.Printf("NFT ID: %d\n", nft.ID)
	fmt.Printf("买家ID: %d\n", userID.(uint))
	fmt.Printf("卖家ID: %d\n", originalSellerID)
	fmt.Printf("价格: %f %s\n", originalPrice, originalPriceUnit)
	fmt.Printf("==================\n")

	transaction := models.Transaction{
		NFTID:        nft.ID,
		BuyerID:      userID.(uint),
		SellerID:     originalSellerID, // 使用保存的原始卖家ID
		Price:        originalPrice,
		PriceUnit:    originalPriceUnit,
		HQCoinTxHash: hqcoinTxHash,
		NFTTxHash:    nftTxHash,
		Status:       "completed",
	}

	if err := dbTx.Create(&transaction).Error; err != nil {
		dbTx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "创建交易记录失败",
			"error":   err.Error(),
		})
		return
	}

	// 6. 更新买卖双方的HQCoin余额
	fmt.Printf("开始更新HQCoin余额...\n")

	// 获取当前余额
	buyerBalance, err := getHQCoinBalanceFromBlockchain(buyerWallet.Address)
	if err != nil {
		fmt.Printf("获取买家余额失败: %v\n", err)
		// 不返回错误，继续执行
	} else {
		// 更新买家余额
		if err := dbTx.Model(&buyerWallet).Update("balance", buyerBalance.String()).Error; err != nil {
			fmt.Printf("更新买家余额失败: %v\n", err)
		} else {
			fmt.Printf("买家余额已更新: %s\n", buyerBalance.String())
		}
	}

	sellerBalance, err := getHQCoinBalanceFromBlockchain(sellerWallet.Address)
	if err != nil {
		fmt.Printf("获取卖家余额失败: %v\n", err)
		// 不返回错误，继续执行
	} else {
		// 更新卖家余额
		if err := dbTx.Model(&sellerWallet).Update("balance", sellerBalance.String()).Error; err != nil {
			fmt.Printf("更新卖家余额失败: %v\n", err)
		} else {
			fmt.Printf("卖家余额已更新: %s\n", sellerBalance.String())
		}
	}

	// 提交事务
	if err := dbTx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "提交事务失败",
			"error":   err.Error(),
		})
		return
	}

	// 事务提交后验证NFT更新
	var finalNFT models.NFT
	if err := database.DB.First(&finalNFT, nft.ID).Error; err != nil {
		fmt.Printf("事务提交后查询NFT失败: %v\n", err)
	} else {
		fmt.Printf("=== 事务提交后NFT信息 ===\n")
		fmt.Printf("NFT ID: %d\n", finalNFT.ID)
		fmt.Printf("最终OwnerID: %v\n", finalNFT.OwnerID)
		if finalNFT.OwnerID != nil {
			fmt.Printf("最终OwnerID值: %d\n", *finalNFT.OwnerID)
		}
		fmt.Printf("最终钱包地址: %s\n", finalNFT.WalletAddress)
		fmt.Printf("======================\n")
	}

	c.JSON(http.StatusOK, gin.H{
		"code":           200,
		"message":        "NFT购买成功",
		"hqcoin_tx_hash": hqcoinTxHash,
		"nft_tx_hash":    nftTxHash,
		"transaction_id": transaction.ID,
	})
}

// GetAllNFTs 获取所有NFT（管理员）
func GetAllNFTs(c *gin.Context) {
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

	// 查询所有NFT
	var nfts []models.NFT
	var total int64

	// 计算总数
	database.DB.Model(&models.NFT{}).Count(&total)

	// 查询NFT记录
	if err := database.DB.
		Preload("Owner").
		Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&nfts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "查询NFT失败",
			"error":   err.Error(),
		})
		return
	}

	// 转换为响应格式
	var responses []models.NFTResponse
	for _, nft := range nfts {
		responses = append(responses, nft.ToResponse())
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data": gin.H{
			"nfts": responses,
			"pagination": gin.H{
				"page":        page,
				"page_size":   pageSize,
				"total":       total,
				"total_pages": (total + int64(pageSize) - 1) / int64(pageSize),
			},
		},
	})
}

// GetNFTStats 获取NFT统计信息（管理员）
func GetNFTStats(c *gin.Context) {
	var stats struct {
		TotalNFTs       int64   `json:"total_nfts"`
		ForSaleCount    int64   `json:"for_sale_count"`
		NotForSaleCount int64   `json:"not_for_sale_count"`
		TotalValue      float64 `json:"total_value"`
		AveragePrice    float64 `json:"average_price"`
	}

	// 总NFT数
	database.DB.Model(&models.NFT{}).Count(&stats.TotalNFTs)

	// 在售NFT数
	database.DB.Model(&models.NFT{}).
		Where("is_for_sale = ?", true).
		Count(&stats.ForSaleCount)

	// 不在售NFT数
	database.DB.Model(&models.NFT{}).
		Where("is_for_sale = ?", false).
		Count(&stats.NotForSaleCount)

	// 总价值（在售NFT的总价格）
	database.DB.Model(&models.NFT{}).
		Where("is_for_sale = ? AND price IS NOT NULL", true).
		Select("COALESCE(SUM(price), 0)").
		Scan(&stats.TotalValue)

	// 平均价格
	if stats.ForSaleCount > 0 {
		stats.AveragePrice = stats.TotalValue / float64(stats.ForSaleCount)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "查询成功",
		"data":    stats,
	})
}
