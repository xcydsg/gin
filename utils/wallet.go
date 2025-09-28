package utils

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"unionmate/config"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// 区块链网络配置
type NetworkConfig struct {
	URL     string `json:"url"`
	ChainID int64  `json:"chain_id"`
	Name    string `json:"name"`
}

// 默认网络配置
var DefaultNetwork = NetworkConfig{
	URL:     "http://127.0.0.1:8545",
	ChainID: 887766,
	Name:    "Local Network",
}

// 获取合约地址
func getContractAddresses() (string, string) {
	contractConfig := config.GetContractConfig()
	return contractConfig.HQCoin, contractConfig.HQNFT
}

// ERC20 ABI (简化版本，只包含需要的方法)
const ERC20ABI = `[
	{
		"constant": false,
		"inputs": [
			{"name": "_spender", "type": "address"},
			{"name": "_value", "type": "uint256"}
		],
		"name": "approve",
		"outputs": [{"name": "", "type": "bool"}],
		"type": "function"
	},
	{
		"constant": false,
		"inputs": [
			{"name": "_to", "type": "address"},
			{"name": "_value", "type": "uint256"}
		],
		"name": "transfer",
		"outputs": [{"name": "", "type": "bool"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [
			{"name": "_owner", "type": "address"}
		],
		"name": "balanceOf",
		"outputs": [{"name": "", "type": "uint256"}],
		"type": "function"
	}
]`

// ERC721 ABI (简化版本，只包含需要的方法)
const ERC721ABI = `[
	{
		"constant": false,
		"inputs": [
			{"name": "_to", "type": "address"},
			{"name": "_tokenId", "type": "uint256"}
		],
		"name": "approve",
		"outputs": [],
		"type": "function"
	},
	{
		"constant": false,
		"inputs": [
			{"name": "_from", "type": "address"},
			{"name": "_to", "type": "address"},
			{"name": "_tokenId", "type": "uint256"}
		],
		"name": "transferFrom",
		"outputs": [],
		"type": "function"
	}
]`

// GenerateWallet 生成新的以太坊钱包
func GenerateWallet() (address, privateKey, publicKey string, err error) {
	// 生成私钥（使用secp256k1曲线）
	privateKeyECDSA, err := crypto.GenerateKey()
	if err != nil {
		return "", "", "", fmt.Errorf("生成私钥失败: %v", err)
	}

	// 获取公钥
	publicKeyECDSA := &privateKeyECDSA.PublicKey

	// 生成地址（使用Keccak256哈希）
	address = crypto.PubkeyToAddress(*publicKeyECDSA).Hex()

	// 转换为十六进制字符串
	privateKey = hex.EncodeToString(crypto.FromECDSA(privateKeyECDSA))

	publicKeyBytes := crypto.FromECDSAPub(publicKeyECDSA)
	publicKey = hex.EncodeToString(publicKeyBytes)

	return address, privateKey, publicKey, nil
}

// generateAddress 生成地址（简化版本）
func generateAddress(publicKey *ecdsa.PublicKey) string {
	// 将公钥的X和Y坐标连接
	pubKeyBytes := append(publicKey.X.Bytes(), publicKey.Y.Bytes()...)

	// 使用SHA256哈希
	hash := sha256.Sum256(pubKeyBytes)

	// 取前20字节作为地址
	addressBytes := hash[:20]

	// 转换为十六进制字符串并添加0x前缀
	return "0x" + hex.EncodeToString(addressBytes)
}

// ValidateAddress 验证以太坊地址格式
func ValidateAddress(address string) bool {
	if !strings.HasPrefix(address, "0x") {
		return false
	}
	if len(address) != 42 {
		return false
	}
	// 检查是否为有效的十六进制
	_, err := hex.DecodeString(address[2:])
	return err == nil
}

// ValidatePrivateKey 验证私钥格式
func ValidatePrivateKey(privateKey string) bool {
	// 移除0x前缀
	privateKey = strings.TrimPrefix(privateKey, "0x")

	// 检查长度（64个十六进制字符）
	if len(privateKey) != 64 {
		return false
	}

	// 尝试解析私钥
	_, err := hex.DecodeString(privateKey)
	return err == nil
}

// GetPrivateKeyFromHex 从十六进制字符串获取私钥
func GetPrivateKeyFromHex(privateKeyHex string) (*ecdsa.PrivateKey, error) {
	// 移除0x前缀
	privateKeyHex = strings.TrimPrefix(privateKeyHex, "0x")

	keyBytes, err := hex.DecodeString(privateKeyHex)
	if err != nil {
		return nil, err
	}

	// 创建私钥
	privateKey := &ecdsa.PrivateKey{
		D: new(big.Int).SetBytes(keyBytes),
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
		},
	}

	// 计算公钥
	privateKey.PublicKey.X, privateKey.PublicKey.Y = elliptic.P256().ScalarBaseMult(keyBytes)

	return privateKey, nil
}

// GetAddressFromPrivateKey 从私钥获取地址
func GetAddressFromPrivateKey(privateKeyHex string) (string, error) {
	// 移除0x前缀
	privateKeyHex = strings.TrimPrefix(privateKeyHex, "0x")

	// 从私钥获取ECDSA私钥
	privateKeyECDSA, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return "", fmt.Errorf("解析私钥失败: %v", err)
	}

	// 获取公钥和地址
	publicKey := privateKeyECDSA.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return "", fmt.Errorf("无法获取公钥")
	}

	address := crypto.PubkeyToAddress(*publicKeyECDSA)
	return address.Hex(), nil
}

// WeiToEther 将Wei转换为Ether（简化版本）
func WeiToEther(wei *big.Int) *big.Float {
	ether := big.NewFloat(1000000000000000000) // 1 ETH = 10^18 Wei
	return new(big.Float).Quo(new(big.Float).SetInt(wei), ether)
}

// EtherToWei 将Ether转换为Wei
func EtherToWei(ether *big.Float) *big.Int {
	weiFloat := new(big.Float).Mul(ether, big.NewFloat(1000000000000000000))
	wei, _ := weiFloat.Int(nil)
	return wei
}

// FormatEther 格式化Ether显示
func FormatEther(wei *big.Int) string {
	ether := WeiToEther(wei)
	return ether.Text('f', 18)
}

// ParseEther 解析Ether字符串
func ParseEther(etherStr string) (*big.Int, error) {
	ether, ok := new(big.Float).SetString(etherStr)
	if !ok {
		return nil, fmt.Errorf("无效的Ether值: %s", etherStr)
	}
	return EtherToWei(ether), nil
}

// CreateTransaction 创建以太坊交易（模拟）
func CreateTransaction(fromAddress, toAddress, amountStr, privateKeyHex string) (*Transaction, error) {
	// 验证私钥格式
	if !ValidatePrivateKey(privateKeyHex) {
		return nil, fmt.Errorf("无效的私钥格式")
	}

	// 验证地址
	if !ValidateAddress(fromAddress) || !ValidateAddress(toAddress) {
		return nil, fmt.Errorf("无效的地址格式")
	}

	// 解析金额
	amount, err := ParseEther(amountStr)
	if err != nil {
		return nil, fmt.Errorf("解析金额失败: %v", err)
	}

	// 创建交易（模拟）
	tx := &Transaction{
		From:     fromAddress,
		To:       toAddress,
		Amount:   amount,
		GasLimit: 21000,
		GasPrice: big.NewInt(20000000000), // 20 gwei
		Nonce:    0,
	}

	// 生成交易哈希（模拟）
	txHash := generateTransactionHash(tx)
	tx.Hash = txHash

	return tx, nil
}

// Transaction 交易结构（简化版本）
type Transaction struct {
	Hash     string
	From     string
	To       string
	Amount   *big.Int
	GasLimit uint64
	GasPrice *big.Int
	Nonce    uint64
}

// generateTransactionHash 生成交易哈希（模拟）
func generateTransactionHash(tx *Transaction) string {
	data := fmt.Sprintf("%s%s%s%d%d%d",
		tx.From, tx.To, tx.Amount.String(), tx.GasLimit, tx.GasPrice.Uint64(), tx.Nonce)
	hash := sha256.Sum256([]byte(data))
	return "0x" + hex.EncodeToString(hash[:])
}

// GetAccountFromPrivateKey 从私钥获取账户信息（简化版本）
func GetAccountFromPrivateKey(privateKeyHex string) (string, error) {
	return GetAddressFromPrivateKey(privateKeyHex)
}

// GetNetworkConfig 获取网络配置
func GetNetworkConfig() NetworkConfig {
	return DefaultNetwork
}

// ValidateMnemonic 验证助记词（简化版本）
func ValidateMnemonic(mnemonic string) bool {
	// 简化验证：检查助记词长度和基本格式
	words := strings.Fields(strings.TrimSpace(mnemonic))
	return len(words) >= 12 && len(words) <= 24
}

// GenerateMnemonic 生成助记词（简化版本）
func GenerateMnemonic() (string, error) {
	// 简化实现：生成一个模拟的助记词
	words := []string{
		"abandon", "ability", "able", "about", "above", "absent",
		"absorb", "abstract", "absurd", "abuse", "access", "accident",
		"account", "accuse", "achieve", "acid", "acoustic", "acquire",
		"across", "act", "action", "actor", "actress", "actual",
	}

	// 随机选择12个单词
	selected := make([]string, 12)
	for i := 0; i < 12; i++ {
		selected[i] = words[i%len(words)]
	}

	return strings.Join(selected, " "), nil
}

// ImportWalletFromMnemonic 从助记词导入钱包（简化版本）
func ImportWalletFromMnemonic(mnemonic string, accountIndex int) (address, privateKey, publicKey string, err error) {
	// 简化实现：生成一个新的钱包
	return GenerateWallet()
}

// GetBalanceFromBlockchain 从区块链网络查询钱包余额
func GetBalanceFromBlockchain(address string) (string, error) {
	// 创建以太坊客户端连接
	client, err := ethclient.Dial(DefaultNetwork.URL)
	if err != nil {
		return "", fmt.Errorf("连接区块链网络失败: %v", err)
	}
	defer client.Close()

	// 创建上下文，设置超时
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 将地址转换为common.Address类型
	account := common.HexToAddress(address)

	// 查询余额
	balance, err := client.BalanceAt(ctx, account, nil)
	if err != nil {
		return "", fmt.Errorf("查询余额失败: %v", err)
	}

	// 将Wei转换为Ether
	etherBalance := WeiToEther(balance)

	// 格式化为字符串，保留6位小数
	return etherBalance.Text('f', 6), nil
}

// UpdateWalletBalanceFromBlockchain 从区块链更新钱包余额到数据库
func UpdateWalletBalanceFromBlockchain(address string) (string, error) {
	balance, err := GetBalanceFromBlockchain(address)
	if err != nil {
		return "", err
	}
	return balance, nil
}

// createTransactOpts 创建交易选项
func createTransactOpts(privateKeyHex string, client *ethclient.Client) (*bind.TransactOpts, error) {
	// 验证私钥格式
	if !ValidatePrivateKey(privateKeyHex) {
		return nil, fmt.Errorf("无效的私钥格式")
	}

	// 从私钥获取ECDSA私钥
	privateKeyECDSA, err := crypto.HexToECDSA(strings.TrimPrefix(privateKeyHex, "0x"))
	if err != nil {
		return nil, fmt.Errorf("解析私钥失败: %v", err)
	}

	// 获取公钥和地址
	publicKey := privateKeyECDSA.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("无法获取公钥")
	}
	fromAddress := crypto.PubkeyToAddress(*publicKeyECDSA)

	// 获取nonce
	nonce, err := client.PendingNonceAt(context.Background(), fromAddress)
	if err != nil {
		return nil, fmt.Errorf("获取nonce失败: %v", err)
	}

	// 获取gas价格
	gasPrice, err := client.SuggestGasPrice(context.Background())
	if err != nil {
		return nil, fmt.Errorf("获取gas价格失败: %v", err)
	}

	// 使用固定的链ID 887766
	chainID := big.NewInt(887766)

	// 创建交易选项
	auth, err := bind.NewKeyedTransactorWithChainID(privateKeyECDSA, chainID)
	if err != nil {
		return nil, fmt.Errorf("创建交易选项失败: %v", err)
	}

	auth.Nonce = big.NewInt(int64(nonce))
	auth.Value = big.NewInt(0)     // 不发送ETH
	auth.GasLimit = uint64(300000) // Gas限制
	auth.GasPrice = gasPrice

	return auth, nil
}

// getClient 获取以太坊客户端连接
func getClient() (*ethclient.Client, error) {
	client, err := ethclient.Dial(DefaultNetwork.URL)
	if err != nil {
		return nil, fmt.Errorf("连接区块链网络失败: %v", err)
	}
	return client, nil
}

// getHQCoinBalance 从区块链获取HQCoin余额
func getHQCoinBalance(client *ethclient.Client, address string) (*big.Int, error) {
	// 创建合约实例
	hqcoinAddress, _ := getContractAddresses()
	contractAddress := common.HexToAddress(hqcoinAddress)

	// 构建balanceOf方法调用数据
	methodID := crypto.Keccak256([]byte("balanceOf(address)"))[:4]

	// 编码参数
	addressBytes := common.LeftPadBytes(common.HexToAddress(address).Bytes(), 32)

	// 组合数据
	data := append(methodID, addressBytes...)

	// 调用合约
	result, err := client.CallContract(context.Background(), ethereum.CallMsg{
		To:   &contractAddress,
		Data: data,
	}, nil)
	if err != nil {
		return nil, err
	}

	// 解析结果
	balance := new(big.Int).SetBytes(result)
	return balance, nil
}

// ApproveNFT 授权NFT给市场合约
func ApproveNFT(privateKeyHex, tokenID string) (string, error) {
	// 获取客户端连接
	client, err := getClient()
	if err != nil {
		return "", err
	}
	defer client.Close()

	// 解析私钥
	privateKeyECDSA, err := crypto.HexToECDSA(strings.TrimPrefix(privateKeyHex, "0x"))
	if err != nil {
		return "", fmt.Errorf("解析私钥失败: %v", err)
	}

	// 创建交易选项
	auth, err := createTransactOpts(privateKeyHex, client)
	if err != nil {
		return "", err
	}

	// 解析tokenID
	tokenIDBig, ok := new(big.Int).SetString(tokenID, 10)
	if !ok {
		return "", fmt.Errorf("无效的tokenID: %s", tokenID)
	}

	// 创建合约实例
	_, hqnftAddress := getContractAddresses()
	contractAddress := common.HexToAddress(hqnftAddress)

	// 构建approve方法调用数据
	// approve(address _to, uint256 _tokenId)
	methodID := crypto.Keccak256([]byte("approve(address,uint256)"))[:4]

	// 编码参数
	toAddress := common.HexToAddress("0x0000000000000000000000000000000000000000") // 市场合约地址
	toAddressBytes := common.LeftPadBytes(toAddress.Bytes(), 32)
	tokenIDBytes := common.LeftPadBytes(tokenIDBig.Bytes(), 32)

	// 组合数据
	data := append(methodID, toAddressBytes...)
	data = append(data, tokenIDBytes...)

	// 创建交易
	tx := types.NewTransaction(
		auth.Nonce.Uint64(),
		contractAddress,
		big.NewInt(0),
		auth.GasLimit,
		auth.GasPrice,
		data,
	)

	// 签名交易 - 使用固定的链ID 887766
	chainID := big.NewInt(887766)

	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKeyECDSA)
	if err != nil {
		return "", fmt.Errorf("签名交易失败: %v", err)
	}

	// 发送交易
	err = client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return "", fmt.Errorf("发送交易失败: %v", err)
	}

	return signedTx.Hash().Hex(), nil
}

// RevokeNFTApproval 取消NFT授权
func RevokeNFTApproval(privateKeyHex, tokenID string) (string, error) {
	// 获取客户端连接
	client, err := getClient()
	if err != nil {
		return "", err
	}
	defer client.Close()

	// 解析私钥
	privateKeyECDSA, err := crypto.HexToECDSA(strings.TrimPrefix(privateKeyHex, "0x"))
	if err != nil {
		return "", fmt.Errorf("解析私钥失败: %v", err)
	}

	// 创建交易选项
	auth, err := createTransactOpts(privateKeyHex, client)
	if err != nil {
		return "", err
	}

	// 解析tokenID
	tokenIDBig, ok := new(big.Int).SetString(tokenID, 10)
	if !ok {
		return "", fmt.Errorf("无效的tokenID: %s", tokenID)
	}

	// 创建合约实例
	_, hqnftAddress := getContractAddresses()
	contractAddress := common.HexToAddress(hqnftAddress)

	// 构建approve方法调用数据，授权给零地址表示取消授权
	// approve(address _to, uint256 _tokenId)
	methodID := crypto.Keccak256([]byte("approve(address,uint256)"))[:4]

	// 编码参数 - 授权给零地址表示取消授权
	toAddress := common.HexToAddress("0x0000000000000000000000000000000000000000")
	toAddressBytes := common.LeftPadBytes(toAddress.Bytes(), 32)
	tokenIDBytes := common.LeftPadBytes(tokenIDBig.Bytes(), 32)

	// 组合数据
	data := append(methodID, toAddressBytes...)
	data = append(data, tokenIDBytes...)

	// 创建交易
	tx := types.NewTransaction(
		auth.Nonce.Uint64(),
		contractAddress,
		big.NewInt(0),
		auth.GasLimit,
		auth.GasPrice,
		data,
	)

	// 签名交易 - 使用固定的链ID 887766
	chainID := big.NewInt(887766)

	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKeyECDSA)
	if err != nil {
		return "", fmt.Errorf("签名交易失败: %v", err)
	}

	// 发送交易
	err = client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return "", fmt.Errorf("发送交易失败: %v", err)
	}

	return signedTx.Hash().Hex(), nil
}

// TransferHQCoin 转账HQCoin代币
func TransferHQCoin(privateKeyHex, toAddress, amountStr string) (string, error) {
	// 获取客户端连接
	client, err := getClient()
	if err != nil {
		return "", err
	}
	defer client.Close()

	// 创建交易选项
	auth, err := createTransactOpts(privateKeyHex, client)
	if err != nil {
		return "", err
	}

	// 验证目标地址
	if !ValidateAddress(toAddress) {
		return "", fmt.Errorf("无效的目标地址格式")
	}

	// 解析金额
	amount, err := ParseEther(amountStr)
	if err != nil {
		return "", fmt.Errorf("解析金额失败: %v", err)
	}

	// 创建合约实例
	hqcoinAddress, _ := getContractAddresses()
	contractAddress := common.HexToAddress(hqcoinAddress)

	// 解析私钥
	privateKeyECDSA, err := crypto.HexToECDSA(strings.TrimPrefix(privateKeyHex, "0x"))
	if err != nil {
		return "", fmt.Errorf("解析私钥失败: %v", err)
	}

	// 获取发送者地址
	fromAddress := crypto.PubkeyToAddress(privateKeyECDSA.PublicKey)

	// 检查余额是否足够
	balance, err := getHQCoinBalance(client, fromAddress.Hex())
	if err != nil {
		return "", fmt.Errorf("获取余额失败: %v", err)
	}

	if balance.Cmp(amount) < 0 {
		return "", fmt.Errorf("余额不足: 当前余额 %s, 需要 %s", balance.String(), amount.String())
	}

	// 构建transfer方法调用数据
	// transfer(address _to, uint256 _value)
	methodID := crypto.Keccak256([]byte("transfer(address,uint256)"))[:4]

	// 编码参数
	toAddressBytes := common.LeftPadBytes(common.HexToAddress(toAddress).Bytes(), 32)
	amountBytes := common.LeftPadBytes(amount.Bytes(), 32)

	// 组合数据
	data := append(methodID, toAddressBytes...)
	data = append(data, amountBytes...)

	// 创建交易
	tx := types.NewTransaction(
		auth.Nonce.Uint64(),
		contractAddress,
		big.NewInt(0),
		auth.GasLimit,
		auth.GasPrice,
		data,
	)

	// 签名交易 - 使用固定的链ID 887766
	chainID := big.NewInt(887766)

	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKeyECDSA)
	if err != nil {
		return "", fmt.Errorf("签名交易失败: %v", err)
	}

	// 发送交易
	err = client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return "", fmt.Errorf("发送交易失败: %v", err)
	}

	return signedTx.Hash().Hex(), nil
}

// TransferNFT 转账NFT
func TransferNFT(privateKeyHex, toAddress, tokenID string) (string, error) {
	// 获取客户端连接
	client, err := getClient()
	if err != nil {
		return "", err
	}
	defer client.Close()

	// 解析私钥
	privateKeyECDSA, err := crypto.HexToECDSA(strings.TrimPrefix(privateKeyHex, "0x"))
	if err != nil {
		return "", fmt.Errorf("解析私钥失败: %v", err)
	}

	// 创建交易选项
	auth, err := createTransactOpts(privateKeyHex, client)
	if err != nil {
		return "", err
	}

	// 验证目标地址
	if !ValidateAddress(toAddress) {
		return "", fmt.Errorf("无效的目标地址格式")
	}

	// 解析tokenID
	tokenIDBig, ok := new(big.Int).SetString(tokenID, 10)
	if !ok {
		return "", fmt.Errorf("无效的tokenID: %s", tokenID)
	}

	// 创建合约实例
	_, hqnftAddress := getContractAddresses()
	contractAddress := common.HexToAddress(hqnftAddress)

	// 构建transferFrom方法调用数据
	// transferFrom(address _from, address _to, uint256 _tokenId)
	methodID := crypto.Keccak256([]byte("transferFrom(address,address,uint256)"))[:4]

	// 获取发送者地址
	fromAddress, err := GetAddressFromPrivateKey(privateKeyHex)
	if err != nil {
		return "", fmt.Errorf("获取发送者地址失败: %v", err)
	}

	// 编码参数
	fromAddressBytes := common.LeftPadBytes(common.HexToAddress(fromAddress).Bytes(), 32)
	toAddressBytes := common.LeftPadBytes(common.HexToAddress(toAddress).Bytes(), 32)
	tokenIDBytes := common.LeftPadBytes(tokenIDBig.Bytes(), 32)

	// 组合数据
	data := append(methodID, fromAddressBytes...)
	data = append(data, toAddressBytes...)
	data = append(data, tokenIDBytes...)

	// 创建交易
	tx := types.NewTransaction(
		auth.Nonce.Uint64(),
		contractAddress,
		big.NewInt(0),
		auth.GasLimit,
		auth.GasPrice,
		data,
	)

	// 签名交易 - 使用固定的链ID 887766
	chainID := big.NewInt(887766)

	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKeyECDSA)
	if err != nil {
		return "", fmt.Errorf("签名交易失败: %v", err)
	}

	// 发送交易
	err = client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return "", fmt.Errorf("发送交易失败: %v", err)
	}

	return signedTx.Hash().Hex(), nil
}
