package service

import (
	"errors"
	"regexp"

	"ginchat/config"
	"ginchat/models"
	"ginchat/utils"

	"gorm.io/gorm"
)

// UserService 用户业务逻辑
type UserService struct{}

// phoneRegexp 大陆手机号：1 开头，第二位 3~9，共 11 位
var phoneRegexp = regexp.MustCompile(`^1[3-9]\d{9}$`)

// 账号状态
const (
	UserStatusDisabled = 2 // 禁用
)

// Register 用户注册
func (s *UserService) Register(name, password, phone string) (*models.UserBasic, error) {
	if name == "" || password == "" {
		return nil, utils.NewBizError("用户名和密码不能为空")
	}
	if len(password) < 6 {
		return nil, utils.NewBizError("密码长度不能少于6位")
	}
	if !phoneRegexp.MatchString(phone) {
		return nil, utils.NewBizError("手机号格式不正确")
	}

	// 手机号查重（快速失败；并发注册由 phone 唯一索引兜底）
	var count int64
	if err := config.Global.DB.Model(&models.UserBasic{}).Where("phone = ?", phone).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, utils.NewBizError("该手机号已注册")
	}

	hash, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}
	user := models.UserBasic{
		Name:     name,
		PassWord: hash,
		Phone:    phone,
	}
	if err := config.Global.DB.Create(&user).Error; err != nil {
		if utils.IsDuplicateKey(err) {
			return nil, utils.NewBizError("该手机号已注册")
		}
		return nil, err
	}
	return &user, nil
}

// Login 用户登录（手机号 + 密码）
// 用户不存在和密码错误统一返回，避免手机号枚举
func (s *UserService) Login(phone, password string) (*models.UserBasic, error) {
	var user models.UserBasic
	if err := config.Global.DB.Where("phone = ?", phone).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, utils.NewBizError("用户名或密码错误")
		}
		return nil, err
	}
	if !utils.CheckPasswordHash(password, user.PassWord) {
		return nil, utils.NewBizError("用户名或密码错误")
	}
	// 密码校验通过后再判断禁用，避免通过提示枚举账号状态
	if user.Status == UserStatusDisabled {
		return nil, utils.NewBizError("账号已被禁用")
	}
	return &user, nil
}

// GetUserByID 按 ID 查询用户
func (s *UserService) GetUserByID(id int64) (*models.UserBasic, error) {
	var user models.UserBasic
	if err := config.Global.DB.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, utils.NewBizError("用户不存在")
		}
		return nil, err
	}
	return &user, nil
}

// UpdateUser 更新用户资料（昵称/头像/性别）
func (s *UserService) UpdateUser(id int64, name, avatar string, sex int32) error {
	updates := map[string]any{}
	if name != "" {
		updates["name"] = name
	}
	if avatar != "" {
		updates["avatar"] = avatar
	}
	if sex != 0 {
		if sex < 1 || sex > 3 {
			return utils.NewBizError("性别取值只能是 1男 2女 3未知")
		}
		updates["sex"] = sex
	}
	if len(updates) == 0 {
		return utils.NewBizError("没有要更新的字段")
	}
	return config.Global.DB.Model(&models.UserBasic{}).Where("id = ?", id).Updates(updates).Error
}
