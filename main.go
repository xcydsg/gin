package main

import (
	"log"
	"net/http"
	"os"

	"unionmate/database"
	"unionmate/handlers"
	"unionmate/middleware"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// 添加panic恢复
	defer func() {
		if r := recover(); r != nil {
			log.Printf("程序发生panic: %v", r)
		}
	}()

	log.Println("程序开始启动...")

	// 加载环境变量
	if err := godotenv.Load(); err != nil {
		log.Println("未找到.env文件，使用默认配置")
	}

	// 设置默认数据库配置
	if os.Getenv("DB_HOST") == "" {
		os.Setenv("DB_HOST", "localhost")
		os.Setenv("DB_PORT", "3306")
		os.Setenv("DB_USER", "root")
		os.Setenv("DB_PASSWORD", "123456")
		os.Setenv("DB_NAME", "unionmate")
	}
	log.Println("环境变量设置完成")

	// 初始化数据库
	log.Println("开始初始化数据库...")
	database.InitDatabase()
	log.Println("数据库初始化完成")

	// 设置Gin模式
	if os.Getenv("GIN_MODE") == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 创建Gin路由器
	r := gin.Default()

	// 添加中间件
	r.Use(middleware.CORS())
	r.Use(middleware.Logger())
	r.Use(gin.Recovery())

	// 健康检查端点
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"message": "服务运行正常",
		})
	})

	// 认证路由组
	auth := r.Group("/api/v1/auth")
	{
		auth.POST("/register", handlers.Register)
		auth.POST("/login", handlers.Login)
		auth.POST("/logout", handlers.Logout)
	}

	// 需要认证的路由组
	api := r.Group("/api/v1")
	api.Use(middleware.AuthMiddleware())
	{
		// 用户资料相关路由
		api.GET("/profile", handlers.GetProfile)
		api.PUT("/profile", handlers.UpdateProfile)

		// 用户管理路由（需要管理员权限）
		users := api.Group("/users")
		users.Use(middleware.AdminMiddleware())
		{
			users.GET("", handlers.GetUsers)
			users.GET("/:id", handlers.GetUser)
			users.POST("", handlers.CreateUser)
			users.PUT("/:id", handlers.UpdateUser)
			users.DELETE("/:id", handlers.DeleteUser)
		}

		// 钱包管理路由
		wallets := api.Group("/wallets")
		{
			wallets.POST("", handlers.CreateWallet)
			wallets.GET("", handlers.GetWallets)
			wallets.GET("/:id", handlers.GetWallet)
			wallets.PUT("/:id/balance", handlers.UpdateWalletBalance)
			wallets.POST("/:id/refresh", handlers.RefreshWalletBalance)
			wallets.GET("/:id/hqcoin", handlers.GetHQCoinBalance)
			wallets.DELETE("/:id", handlers.DeleteWallet)
			wallets.POST("/transfer", handlers.TransferETH)
			wallets.POST("/transfer-hqcoin", handlers.TransferHQCoin)
			wallets.POST("/import", handlers.ImportWalletFromMnemonic)
			wallets.POST("/mnemonic/generate", handlers.GenerateMnemonic)
		}

		// NFT管理路由
		nfts := api.Group("/nfts")
		{
			nfts.POST("", handlers.CreateNFT)
			nfts.GET("", handlers.GetNFTs)
			nfts.GET("/:id", handlers.GetNFT)
			nfts.POST("/upload", handlers.UploadImage)
			nfts.GET("/wallets", handlers.GetUserWallets)

			// NFT市场路由
			nfts.GET("/marketplace", handlers.GetMarketplaceNFTs)
			nfts.POST("/:id/sell", handlers.SellNFT)
			nfts.POST("/:id/cancel-sale", handlers.CancelSale)
			nfts.POST("/:id/buy", handlers.BuyNFT)

			// 管理员NFT管理路由
			nfts.GET("/all", handlers.GetAllNFTs)
			nfts.GET("/stats", handlers.GetNFTStats)
		}

		// 交易管理路由
		transactions := api.Group("/transactions")
		{
			transactions.GET("/my", handlers.GetUserTransactions)
			transactions.GET("/all", handlers.GetAllTransactions)
			transactions.GET("/stats", handlers.GetTransactionStats)
		}

		// 网络配置路由
		api.GET("/network", handlers.GetNetworkConfig)

		// 示例路由
		api.GET("/hello", handlers.Hello)
		api.POST("/echo", handlers.Echo)
	}

	// 获取端口
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// 启动服务器
	log.Printf("服务器启动在端口 %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal("服务器启动失败:", err)
	}
}
