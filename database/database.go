package database

import (
	"fmt"
	"log"
	"os"

	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// InitDatabase 初始化数据库连接
func InitDatabase() {
	var err error
	var dialector gorm.Dialector

	// 获取数据库配置
	dbHost := os.Getenv("DB_HOST")
	dbPort := os.Getenv("DB_PORT")
	dbUser := os.Getenv("DB_USER")
	dbPassword := os.Getenv("DB_PASSWORD")
	dbName := os.Getenv("DB_NAME")

	// 如果没有配置数据库，使用SQLite作为默认数据库
	if dbHost == "" || dbUser == "" || dbName == "" {
		log.Println("使用SQLite数据库")
		dialector = sqlite.Open("unionmate.db")
	} else {
		// 使用MySQL
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			dbUser, dbPassword, dbHost, dbPort, dbName)
		log.Printf("连接MySQL数据库: %s:%s/%s", dbHost, dbPort, dbName)
		dialector = mysql.Open(dsn)
	}

	// 连接数据库
	DB, err = gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		log.Fatal("数据库连接失败:", err)
	}

	// 数据库迁移已禁用
	// err = DB.AutoMigrate(&models.User{}, &models.Wallet{}, &models.NFT{}, &models.Transaction{})
	// if err != nil {
	// 	log.Fatal("数据库迁移失败:", err)
	// }

	log.Println("数据库连接成功")
}

// GetDB 获取数据库实例
func GetDB() *gorm.DB {
	return DB
}
