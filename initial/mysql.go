package initial

import (
	"fmt"
	"ginchat/config"
	"ginchat/models"
	"log"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func InitMySQL() {
	serverDSN := fmt.Sprintf("%s:%s@tcp(%s:%d)/?charset=utf8mb4", config.Global.MySQL.User,
		config.Global.MySQL.Password,
		config.Global.MySQL.Host,
		config.Global.MySQL.Port)
	// 先连到 MySQL 实例（不指定库）建库，建完即关闭这个临时连接
	serverDB, err := gorm.Open(mysql.Open(serverDSN))
	if err != nil {
		log.Fatal("Faild to connent Mysql:", err)
	}
	if err := serverDB.Exec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` DEFAULT CHARACTER SET utf8mb4",
		config.Global.MySQL.Name)).Error; err != nil {
		log.Fatal("Failed to create database:", err)
	}
	if sqlDB, err := serverDB.DB(); err == nil {
		sqlDB.Close()
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		config.Global.MySQL.User,
		config.Global.MySQL.Password,
		config.Global.MySQL.Host,
		config.Global.MySQL.Port,
		config.Global.MySQL.Name)
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		log.Fatal("Faild to connent Mysql:", err)
	}

	// 连接池上限：防止高并发时打爆数据库
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal("Failed to get sql.DB:", err)
	}
	if config.Global.MySQL.MaxCon > 0 {
		sqlDB.SetMaxOpenConns(config.Global.MySQL.MaxCon)
	}

	if err := db.AutoMigrate(
		&models.UserBasic{},
		&models.Room{},
		&models.RoomFriend{},
		&models.RoomGroup{},
		&models.GroupMember{},
		&models.Message{},
		&models.UserFriend{},
		&models.UserApply{},
	); err != nil {
		log.Fatal("AutoMigrate 失败:", err)
	}
	config.Global.DB = db
}
