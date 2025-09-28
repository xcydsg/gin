package config

// 合约配置
type ContractConfig struct {
	HQCoin string `json:"hqcoin"`
	HQNFT  string `json:"hqnft"`
}

// 默认合约配置
var DefaultContractConfig = ContractConfig{
	HQCoin: "0x440ED5CffB7625F2837554D98D4261FF8509DB45", // 需要替换为实际部署的HQCoin合约地址
	HQNFT:  "0x7B06bEEE851713cdb5ae57a707DE6C68c97cc2E5", // 需要替换为实际部署的HQNFT合约地址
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
