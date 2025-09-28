package config

// 合约配置
type ContractConfig struct {
	HQCoin string `json:"hqcoin"`
	HQNFT  string `json:"hqnft"`
}

// 默认合约配置
var DefaultContractConfig = ContractConfig{
	HQCoin: "0xc7Aa527F4E2563C92256a20F4DBc7910cf086D56", // HQCoin合约地址
	HQNFT:  "0x0f1b042D6aF4f4950da6B6f4Ad2AE68b87A10709", // HQNFT合约地址
}

// 获取合约配置
func GetContractConfig() ContractConfig {
	return DefaultContractConfig
}

// 更新合约地址
func UpdateContractAddresses(hqcoin, hqnft string) {
	DefaultContractConfig.HQCoin = hqcoin
	DefaultContractConfig.HQNFT = hqnft
}
